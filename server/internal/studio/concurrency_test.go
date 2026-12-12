package studio

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func createOwner(t *testing.T, db *Store) (visitor, string) {
	t.Helper()
	v, _, e := db.newVisitor(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	return v, ownedProject(t, db, v.id)
}
func ownedProject(t *testing.T, db *Store, v string) string {
	t.Helper()
	p, created, e := db.create(t.Context(), v, CreateProject{uuid.NewString(), "并发测试"})
	if e != nil || !created {
		t.Fatalf("new project %v", e)
	}
	return p.ID
}
func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	var v *problem
	if !errors.As(err, &v) || v.Code != want {
		t.Fatalf("expected %s, got %v", want, err)
	}
}
func validRun() CreateRun { return CreateRun{uuid.NewString(), new(int), "生成内容"} }
func bucketCount(t *testing.T, db *Store, expected int) {
	t.Helper()
	rows, err := db.db.Query(t.Context(), `SELECT scope,sum(count) FROM usage GROUP BY scope`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var scope string
		var count int
		if err = rows.Scan(&scope, &count); err != nil {
			t.Fatal(err)
		}
		if count != expected {
			t.Errorf("%s count %d want %d", scope, count, expected)
		}
		n++
	}
	if rows.Err() != nil || n != 4 {
		t.Fatalf("buckets %d", n)
	}
}
func TestBudgetAndParallelSubmissions(t *testing.T) {
	t.Run("one request versus twelve clients", func(t *testing.T) {
		db := isolatedStore(t)
		m := &fixture{gate: make(chan struct{})}
		h := NewHTTP(t.Context(), db, m)
		c := &webClient{handler: h.Router()}
		c.session(t)
		p := c.project(t)
		payload, _ := json.Marshal(validRun())
		type result struct {
			status int
			id     string
		}
		results := make(chan result, 12)
		start := make(chan struct{})
		for range 12 {
			go func() {
				<-start
				req := httptest.NewRequest("POST", testOrigin+"/api/projects/"+p.ID+"/runs", bytes.NewReader(payload))
				req.Header.Set("Origin", testOrigin)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Cookie", c.cookie)
				w := httptest.NewRecorder()
				c.handler.ServeHTTP(w, req)
				var r Run
				_ = json.Unmarshal(w.Body.Bytes(), &r)
				results <- result{w.Code, r.ID}
			}()
		}
		close(start)
		accepted, replays := 0, 0
		ids := map[string]bool{}
		for range 12 {
			r := <-results
			ids[r.id] = true
			if r.status == 202 {
				accepted++
			} else if r.status == 200 {
				replays++
			}
		}
		close(m.gate)
		h.Wait()
		if accepted != 1 || replays != 11 || len(ids) != 1 || len(m.plans) != 1 || len(m.builds) != 1 {
			t.Fatalf("accepted %d replays %d", accepted, replays)
		}
		bucketCount(t, db, 1)
		var d Detail
		c.send(t, "GET", "/api/projects/"+p.ID, nil, 200, &d)
		if len(d.Versions) != 1 || len(d.Runs) != 1 || d.Project.CurrentVersion != 1 {
			t.Fatal("duplicate result")
		}
	})
	t.Run("two connections compete for last global slot", func(t *testing.T) {
		db := isolatedStore(t)
		db.cfg.Limits.Total = 1
		second, e := Open(t.Context(), db.cfg)
		if e != nil {
			t.Fatal(e)
		}
		defer second.Close()
		type result struct {
			job job
			e   error
		}
		results := make(chan result, 2)
		start := make(chan struct{})
		for i, conn := range []*Store{db, second} {
			v, pid := createOwner(t, conn)
			go func() {
				<-start
				r, _, e := conn.accept(t.Context(), v.id, strconv.Itoa(i), pid, validRun())
				results <- result{job{r, v.id}, e}
			}()
		}
		close(start)
		m := &fixture{}
		for range 2 {
			x := <-results
			if x.e != nil {
				requireCode(t, x.e, "TOTAL_LIMIT")
			} else {
				db.process(t.Context(), x.job, m)
			}
		}
		if len(m.builds) != 1 || len(m.plans) != 1 {
			t.Fatal("more than one model task")
		}
		bucketCount(t, db, 1)
		var snapshots, heads int
		_ = db.db.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM versions),(SELECT count(*) FROM projects WHERE current_version=1)`).Scan(&snapshots, &heads)
		if snapshots != 1 || heads != 1 {
			t.Fatalf("snapshots %d heads %d", snapshots, heads)
		}
		_, e = db.db.Exec(t.Context(), "DELETE FROM visitors")
		if e != nil {
			t.Fatal(e)
		}
		bucketCount(t, db, 1)
		v, pid := createOwner(t, second)
		_, _, e = second.accept(t.Context(), v.id, "fresh", pid, validRun())
		requireCode(t, e, "TOTAL_LIMIT")
	})
	for _, row := range []struct {
		name   string
		limits Limits
		want   string
	}{
		{"visitor", Limits{1, 100, 100, 100}, "DAILY_LIMIT"}, {"ip", Limits{100, 1, 100, 100}, "DAILY_LIMIT"},
		{"global-day", Limits{100, 100, 1, 100}, "DAILY_LIMIT"}, {"total", Limits{100, 100, 100, 1}, "TOTAL_LIMIT"},
	} {
		t.Run(row.name, func(t *testing.T) {
			db := isolatedStore(t)
			db.cfg.Limits = row.limits
			v, p := createOwner(t, db)
			ip := "A"
			_, _, e := db.accept(t.Context(), v.id, ip, p, validRun())
			if e != nil {
				t.Fatal(e)
			}
			if row.name != "visitor" {
				v, p = createOwner(t, db)
			} else {
				p = ownedProject(t, db, v.id)
			}
			if row.name != "ip" {
				ip = "B"
			}
			_, _, e = db.accept(t.Context(), v.id, ip, p, validRun())
			requireCode(t, e, row.want)
			q, e := db.quota(t.Context(), v.id, ip)
			if e != nil || q.Remaining != 0 || q.LifetimeExhausted != (row.name == "total") {
				t.Fatal("budget view")
			}
			bucketCount(t, db, 1)
		})
	}
}

func TestCapacityExpiryAndLateWrite(t *testing.T) {
	db := isolatedStore(t)
	ctx := t.Context()
	v, pid := createOwner(t, db)
	r, _, e := db.accept(ctx, v.id, "a", pid, validRun())
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = db.accept(ctx, v.id, "a", pid, validRun())
	requireCode(t, e, "PROJECT_BUSY")
	for range 2 {
		_, _, e = db.accept(ctx, v.id, "a", ownedProject(t, db, v.id), validRun())
		if e != nil {
			t.Fatal(e)
		}
	}
	_, _, e = db.accept(ctx, v.id, "a", ownedProject(t, db, v.id), validRun())
	requireCode(t, e, "SERVER_BUSY")
	bucketCount(t, db, 3)
	if e = db.stage(ctx, &r, "planning", 1); e != nil {
		t.Fatal(e)
	}
	b := goodBrief()
	r.Brief = &b
	for _, stage := range []string{"generating", "checking"} {
		if e = db.stage(ctx, &r, stage, 2); e != nil {
			t.Fatal(e)
		}
		saved, err := db.run(ctx, v.id, pid, r.ID)
		if err != nil || saved.Status != stage || saved.Brief == nil {
			t.Fatal("not observable")
		}
	}
	if _, e = db.db.Exec(ctx, `UPDATE runs SET created_at=now()-interval '121 seconds' WHERE id=$1`, r.ID); e != nil {
		t.Fatal(e)
	}
	if e = db.expire(ctx); e != nil {
		t.Fatal(e)
	}
	after, e := db.run(ctx, v.id, pid, r.ID)
	if e != nil || after.Status != "interrupted" || *after.ErrorCode != "RUN_EXPIRED" {
		t.Fatal("missing expiry")
	}
	if e = db.save(ctx, r, v.id, artifact{"迟到结果", testHTML}); !errors.Is(e, errStale) {
		t.Fatal("late save committed")
	}
	if _, _, e = db.accept(ctx, v.id, "a", pid, validRun()); e != nil {
		t.Fatal(e)
	}
	bucketCount(t, db, 4)
}
func TestReplayRestore(t *testing.T) {
	db := isolatedStore(t)
	h := NewHTTP(t.Context(), db, &fixture{})
	c := &webClient{handler: h.Router()}
	c.session(t)
	p := c.project(t)
	c.generate(t, h, p.ID, 0, "首次")
	c.generate(t, h, p.ID, 1, "再做一版")
	var visitor string
	if e := db.db.QueryRow(t.Context(), "SELECT visitor_id::text FROM projects WHERE id=$1", p.ID).Scan(&visitor); e != nil {
		t.Fatal(e)
	}
	op := Restore{uuid.NewString(), 2, 1}
	var wg sync.WaitGroup
	var mu sync.Mutex
	count := 0
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, added, e := db.restore(t.Context(), visitor, p.ID, op)
			if e != nil || v.Number != 3 {
				t.Errorf("restore response v%d, error %v", v.Number, e)
			}
			if added {
				mu.Lock()
				count++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if count != 1 {
		t.Fatal(count)
	}
	bucketCount(t, db, 2)
}
func TestSchemaAndForeignKeys(t *testing.T) {
	db := isolatedStore(t)
	ctx := t.Context()
	// The embedded migration is the signed-off contract, including all types, defaults and references.
	source, e := os.ReadFile("../../../docs/contracts/schema.sql")
	if e != nil {
		t.Fatal(e)
	}
	migration, e := os.ReadFile("../../migrations/001_schema.sql")
	if e != nil || !bytes.Equal(source, migration) {
		t.Fatal("contract and migration differ")
	}
	var cols, tables, refs, indexes int
	if e = db.db.QueryRow(ctx, `SELECT count(*),count(distinct table_name) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name!='schema_migrations'`).Scan(&cols, &tables); e != nil {
		t.Fatal(e)
	}
	if e = db.db.QueryRow(ctx, `SELECT count(*) FROM information_schema.table_constraints WHERE table_schema=current_schema() AND constraint_type='FOREIGN KEY'`).Scan(&refs); e != nil {
		t.Fatal(e)
	}
	if e = db.db.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname=current_schema() AND tablename<>'schema_migrations'`).Scan(&indexes); e != nil {
		t.Fatal(e)
	}
	if cols != 41 || tables != 5 || refs != 8 || indexes != 13 {
		t.Fatalf("columns=%d tables=%d references=%d indexes=%d", cols, tables, refs, indexes)
	}
	v, a := createOwner(t, db)
	b := ownedProject(t, db, v.id)
	r, _, e := db.accept(ctx, v.id, "local", a, validRun())
	if e != nil {
		t.Fatal(e)
	}
	db.process(ctx, job{r, v.id}, &fixture{})
	reject := func(code, query string, args ...any) {
		t.Helper()
		_, err := db.db.Exec(ctx, query, args...)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != code {
			t.Fatalf("expected %s: %v", code, err)
		}
	}
	reject("23503", "UPDATE projects SET current_version=1 WHERE id=$1", b)
	reject("23503", "UPDATE projects SET current_version=3 WHERE id=$1", a)
	reject("23514", "UPDATE versions SET content_hash='incorrect' WHERE project_id=$1", a)
	reject("23514", "UPDATE runs SET result_version=null WHERE id=$1", r.ID)
	reject("23514", "UPDATE runs SET finished_at=null WHERE id=$1", r.ID)
	reject("23505", "INSERT INTO projects(id,visitor_id,create_request_id,name) SELECT $1,visitor_id,create_request_id,name FROM projects WHERE id=$2", uuid.NewString(), a)
	large := strings.Repeat("x", maxHTML+1)
	reject("23514", "UPDATE versions SET html=$1,content_hash=$2 WHERE project_id=$3", large, digest(large), a)
	reject("23505", "INSERT INTO runs(id,project_id,request_id,prompt) VALUES($1,$2,$3,'duplicate')", uuid.NewString(), a, r.RequestID)
	// Expired and cleared visitors cannot recover data by reusing old tokens.
	_, token, e := db.newVisitor(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.db.Exec(ctx, "UPDATE visitors SET created_at=now()-interval '31 days',expires_at=now()-interval '1 day' WHERE token_hash=$1", digest(token)); e != nil {
		t.Fatal(e)
	}
	if _, e = db.identify(ctx, token); !errors.Is(e, noSession) {
		t.Fatal("expired cookie accepted")
	}
}

func TestUnavailableAndStaticFiles(t *testing.T) {
	db := isolatedStore(t)
	h := NewHTTP(t.Context(), db, &fixture{})
	c := &webClient{handler: h.Router()}
	for _, path := range []string{"/deepseek.key", "/docs/", "/server/cmd/server/main.go", "/_next/static/../../go.mod", "/migrations/001_schema.sql"} {
		c.send(t, "GET", path, nil, 404, nil)
	}
	db.Close()
	c.send(t, "GET", "/readyz", nil, 503, nil)
	c.send(t, "GET", "/healthz", nil, 200, nil)
}
