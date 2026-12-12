package studio

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"atomstudio/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	db  *pgxpool.Pool
	cfg Config
}

func Open(ctx context.Context, cfg Config) (*Store, error) {
	c, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid database URL")
	}
	c.MaxConns = 8
	c.MinConns = 0
	c.MaxConnIdleTime = 2 * time.Minute
	c.MaxConnLifetime = 30 * time.Minute
	c.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	c.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		conn.TypeMap().RegisterType(&pgtype.Type{Name: "timestamptz", OID: pgtype.TimestamptzOID, Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC}})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, c)
	if err != nil {
		return nil, err
	}
	if err = migrations.Apply(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{db: pool, cfg: cfg}, nil
}
func (s *Store) Close() { s.db.Close() }
func (s *Store) Ready(ctx context.Context) error {
	_, err := s.db.Exec(ctx, "SELECT p.id, v.expires_at, r.id, x.number, u.count FROM projects p, visitors v, runs r, versions x, usage u LIMIT 0")
	return err
}

type scanner interface{ Scan(...any) error }

func lookup(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	return err
}

const projectFields = "id::text,create_request_id::text,name,coalesce(current_version,0),created_at,updated_at"
const runFields = "id::text,project_id::text,request_id::text,coalesce(base_version,0),prompt,status,brief,error_code,result_version,model,model_calls,input_tokens,output_tokens,created_at,updated_at,finished_at"
const versionFields = "project_id::text,number,request_id::text,parent_number,restored_from,summary,content_hash,created_at"
const active = "status IN ('accepted','planning','generating','checking')"

func projectRow(row scanner) (p Project, err error) {
	err = row.Scan(&p.ID, &p.CreateRequestID, &p.Name, &p.CurrentVersion, &p.CreatedAt, &p.UpdatedAt)
	return
}
func runRow(row scanner) (r Run, err error) {
	err = row.Scan(&r.ID, &r.ProjectID, &r.RequestID, &r.BaseVersion, &r.Prompt, &r.Status, &r.Brief, &r.ErrorCode, &r.ResultVersion, &r.Model, &r.ModelCalls, &r.InputTokens, &r.OutputTokens, &r.CreatedAt, &r.UpdatedAt, &r.FinishedAt)
	return
}
func (v *VersionSummary) fields() []any {
	return []any{&v.ProjectID, &v.Number, &v.RequestID, &v.ParentNumber, &v.RestoredFrom, &v.Summary, &v.ContentHash, &v.CreatedAt}
}
func versionRow(row scanner) (v VersionSummary, err error) { err = row.Scan(v.fields()...); return }

type visitor struct {
	id      string
	expires time.Time
}

func (s *Store) identify(ctx context.Context, token string) (v visitor, err error) {
	if len(token) != 43 {
		return v, noSession
	}
	err = s.db.QueryRow(ctx, "SELECT id::text,expires_at FROM visitors WHERE token_hash=$1 AND expires_at>now()", digest(token)).Scan(&v.id, &v.expires)
	if errors.Is(err, pgx.ErrNoRows) {
		err = noSession
	}
	return
}
func (s *Store) newVisitor(ctx context.Context) (v visitor, token string, err error) {
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return
	}
	token = base64.RawURLEncoding.EncodeToString(key[:])
	v.id = uuid.NewString()
	err = s.db.QueryRow(ctx, `INSERT INTO visitors(id,token_hash,expires_at) VALUES ($1,$2,now()+interval '720 hours') RETURNING expires_at`, v.id, digest(token)).Scan(&v.expires)
	return
}

type bucket struct {
	scope, key, day string
	max             int
}

var beijing = time.FixedZone("UTC+8", 8*3600)

func (s *Store) buckets(when time.Time, id, ip string) ([]bucket, time.Time) {
	t := when.In(beijing)
	today := t.Format("2006-01-02")
	reset := time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, beijing).UTC()
	keyed := func(scope, sub string) string {
		h := hmac.New(sha256.New, []byte(s.cfg.Salt))
		h.Write([]byte(scope + "|" + today + "|" + sub))
		return hex.EncodeToString(h.Sum(nil))
	}
	l := s.cfg.Limits
	return []bucket{{"global_total", "all", "1970-01-01", l.Total}, {"global_day", "all", today, l.Daily}, {"ip_day", keyed("ip_day", ip), today, l.IP}, {"visitor_day", keyed("visitor_day", id), today, l.Visitor}}, reset
}
func (s *Store) quota(ctx context.Context, visitor, ip string) (q Quota, err error) {
	b, reset := s.buckets(time.Now(), visitor, ip)
	q.ResetsAt = reset
	q.Remaining = b[0].max
	rows, e := s.db.Query(ctx, `SELECT scope,count FROM usage WHERE (scope='global_total' AND subject_hash='all' AND period=DATE '1970-01-01') OR
  (period=$1::text::date AND ((scope='global_day' AND subject_hash='all') OR
  (scope='ip_day' AND subject_hash=$2) OR (scope='visitor_day' AND subject_hash=$3)))`, b[1].day, b[2].key, b[3].key)
	if e != nil {
		return q, e
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if e = rows.Scan(&k, &n); e != nil {
			return q, e
		}
		counts[k] = n
	}
	if e = rows.Err(); e != nil {
		return q, e
	}
	for _, x := range b {
		q.Remaining = min(q.Remaining, max(0, x.max-counts[x.scope]))
	}
	q.LifetimeExhausted = counts["global_total"] >= b[0].max
	return q, nil
}

// The first update locks the global counter. All four increments roll back together.
func (s *Store) reserve(ctx context.Context, tx pgx.Tx, id, ip string) error {
	b, reset := s.buckets(time.Now(), id, ip)
	for _, x := range b {
		tag, err := tx.Exec(ctx, `INSERT INTO usage(scope,subject_hash,period,count) VALUES ($1,$2,$3::text::date,1)
  ON CONFLICT(scope,subject_hash,period) DO UPDATE SET count=usage.count+1,updated_at=clock_timestamp()
  WHERE usage.count<$4`, x.scope, x.key, x.day, x.max)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			if x.scope == "global_total" {
				return fail(403, "TOTAL_LIMIT", "演示生成额度已用完，已有作品仍可使用。")
			}
			return &problem{429, "DAILY_LIMIT", "今日可用次数已用完，请在北京时间次日零点后重试。", max(1, int(time.Until(reset).Seconds())+1)}
		}
	}
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM runs WHERE "+active).Scan(&n); err != nil {
		return err
	}
	if n >= 3 {
		return &problem{429, "SERVER_BUSY", "目前有多个任务正在生成，请稍后再试。", 5}
	}
	return nil
}

func (s *Store) projects(ctx context.Context, id string) ([]Project, error) {
	rows, err := s.db.Query(ctx, "SELECT "+projectFields+" FROM projects WHERE visitor_id=$1 ORDER BY updated_at DESC,id DESC", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := projectRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) create(ctx context.Context, visitor string, in CreateProject) (Project, bool, error) {
	p, e := projectRow(s.db.QueryRow(ctx, `INSERT INTO projects(id,visitor_id,create_request_id,name) VALUES($1,$2,$3,$4)
 ON CONFLICT(visitor_id,create_request_id) DO NOTHING RETURNING `+projectFields, uuid.NewString(), visitor, in.RequestID, in.Name))
	if !errors.Is(e, pgx.ErrNoRows) {
		return p, e == nil, e
	}
	p, e = projectRow(s.db.QueryRow(ctx, "SELECT "+projectFields+" FROM projects WHERE visitor_id=$1 AND create_request_id=$2", visitor, in.RequestID))
	if e == nil && p.Name != in.Name {
		return p, false, mismatch
	}
	return p, false, e
}
func (s *Store) detail(ctx context.Context, id, pid string) (out Detail, err error) {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	out.Project, err = projectRow(tx.QueryRow(ctx, "SELECT "+projectFields+" FROM projects WHERE id=$1 AND visitor_id=$2", pid, id))
	if err != nil {
		return out, lookup(err)
	}
	out.Runs = []Run{}
	out.Versions = []VersionSummary{}
	rows, err := tx.Query(ctx, "SELECT "+runFields+" FROM runs WHERE project_id=$1 ORDER BY created_at,id", pid)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		r, e := runRow(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		if isActive(r.Status) {
			out.ActiveRunID = &r.ID
		}
		out.Runs = append(out.Runs, r)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, "SELECT "+versionFields+" FROM versions WHERE project_id=$1 ORDER BY number DESC", pid)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		v, e := versionRow(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		out.Versions = append(out.Versions, v)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) run(ctx context.Context, id, pid, rid string) (Run, error) {
	r, e := runRow(s.db.QueryRow(ctx, "SELECT "+runFields+" FROM runs WHERE project_id=$1 AND id=$2 AND EXISTS(SELECT FROM projects WHERE id=$1 AND visitor_id=$3)", pid, rid, id))
	return r, lookup(e)
}
func (s *Store) version(ctx context.Context, id, pid string, n int) (v Version, err error) {
	err = s.db.QueryRow(ctx, "SELECT "+versionFields+",html FROM versions WHERE project_id=$1 AND number=$2 AND EXISTS (SELECT FROM projects WHERE id=$1 AND visitor_id=$3)", pid, n, id).Scan(append(v.fields(), &v.HTML)...)
	return v, lookup(err)
}

type job struct {
	run     Run
	visitor string
}

// Both write operations serialize on the same project. A replay is recognized
// before checking the current head, allowance or availability of a new worker.
func lockHead(ctx context.Context, tx pgx.Tx, id, pid string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, "SELECT coalesce(current_version,0) FROM projects WHERE id=$1 AND visitor_id=$2 FOR UPDATE", pid, id).Scan(&n)
	return n, lookup(err)
}
func checkBusy(ctx context.Context, tx pgx.Tx, pid string) error {
	var running bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM runs WHERE project_id=$1 AND "+active+")", pid).Scan(&running)
	if err != nil {
		return err
	}
	if running {
		return busy
	}
	return nil
}
func (s *Store) accept(ctx context.Context, id, ip, pid string, in CreateRun) (r Run, created bool, err error) {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return r, false, e
	}
	defer tx.Rollback(context.Background())
	head, e := lockHead(ctx, tx, id, pid)
	if e != nil {
		return r, false, e
	}
	r, e = runRow(tx.QueryRow(ctx, "SELECT "+runFields+" FROM runs WHERE project_id=$1 AND request_id=$2", pid, in.RequestID))
	if e == nil {
		if r.Prompt != in.Prompt || r.BaseVersion != *in.BaseVersion {
			return r, false, mismatch
		}
		return r, false, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return r, false, e
	}
	var used bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM versions WHERE project_id=$1 AND request_id=$2)", pid, in.RequestID).Scan(&used); e != nil {
		return r, false, e
	}
	if used {
		return r, false, mismatch
	}
	if *in.BaseVersion != head {
		return r, false, conflict
	}
	if e = checkBusy(ctx, tx, pid); e != nil {
		return r, false, e
	}
	if !s.cfg.CanGenerate() {
		return r, false, disabled
	}
	if e = s.reserve(ctx, tx, id, ip); e != nil {
		return r, false, e
	}
	r, e = runRow(tx.QueryRow(ctx, `INSERT INTO runs(id,project_id,request_id,base_version,prompt)
 VALUES($1,$2,$3,NULLIF($4::int,0),$5) RETURNING `+runFields, uuid.NewString(), pid, in.RequestID, head, in.Prompt))
	if e != nil {
		return r, false, e
	}
	if _, e = tx.Exec(ctx, "UPDATE projects SET updated_at=clock_timestamp() WHERE id=$1", pid); e != nil {
		return r, false, e
	}
	e = tx.Commit(ctx)
	return r, e == nil, e
}
func (s *Store) restore(ctx context.Context, id, pid string, in Restore) (v VersionSummary, created bool, err error) {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return v, false, e
	}
	defer tx.Rollback(context.Background())
	head, e := lockHead(ctx, tx, id, pid)
	if e != nil {
		return v, false, e
	}
	v, e = versionRow(tx.QueryRow(ctx, "SELECT "+versionFields+" FROM versions WHERE project_id=$1 AND request_id=$2", pid, in.RequestID))
	if e == nil {
		if v.RestoredFrom == nil || *v.RestoredFrom != in.TargetVersion || v.ParentNumber == nil || *v.ParentNumber != in.BaseVersion {
			return v, false, mismatch
		}
		return v, false, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return v, false, e
	}
	var used bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM runs WHERE project_id=$1 AND request_id=$2)", pid, in.RequestID).Scan(&used); e != nil {
		return v, false, e
	}
	if used {
		return v, false, mismatch
	}
	if head != in.BaseVersion {
		return v, false, conflict
	}
	if e = checkBusy(ctx, tx, pid); e != nil {
		return v, false, e
	}
	v, e = versionRow(tx.QueryRow(ctx, `INSERT INTO versions(project_id,number,request_id,parent_number,restored_from,summary,html,content_hash)
 SELECT project_id,$1::int+1,$2,$1::int,number,'恢复自 v'||number::text,html,content_hash FROM versions
 WHERE project_id=$3 AND number=$4 RETURNING `+versionFields, head, in.RequestID, pid, in.TargetVersion))
	if e != nil {
		return v, false, lookup(e)
	}
	if _, e = tx.Exec(ctx, "UPDATE projects SET current_version=$2, updated_at=clock_timestamp() WHERE id=$1", pid, v.Number); e != nil {
		return v, false, e
	}
	e = tx.Commit(ctx)
	return v, e == nil, e
}
