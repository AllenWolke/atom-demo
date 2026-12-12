package studio

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const testOrigin = "http://localhost:8787"

func isolatedStore(t *testing.T) *Store {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set TEST_DATABASE_URL to an isolated local PostgreSQL database")
	}
	u, e := url.Parse(raw)
	if e != nil || !(u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1") {
		t.Fatal("integration tests require a local test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, e := pgx.Connect(ctx, raw)
	if e != nil {
		t.Fatal("cannot connect to local test database")
	}
	schema := "studio_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, e = conn.Exec(ctx, "CREATE SCHEMA "+quoted); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer conn.Close(cleanup)
		if _, e := conn.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); e != nil {
			t.Error(e)
		}
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	cfg := Config{DatabaseURL: u.String(), Key: "fake-for-tests-only", Salt: "local-tests-synthetic-salt", Enabled: true, Limits: defaultLimits(), Origin: testOrigin, StaticDir: "../../../web/out"}
	db, e := Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(db.Close)
	return db
}

type fixture struct {
	mu            sync.Mutex
	plans, builds []workContext
	slow          bool
	gate          chan struct{}
}

func (f *fixture) Plan(ctx context.Context, in workContext) (Brief, usage, error) {
	f.mu.Lock()
	f.plans = append(f.plans, in)
	f.mu.Unlock()
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return Brief{}, usage{}, ctx.Err()
		}
	}
	if f.slow && strings.Contains(in.Prompt, "分阶段") {
		time.Sleep(2400 * time.Millisecond)
	}
	b := goodBrief()
	switch in.Prompt {
	case "补充规则":
		b.Action = "clarify"
		b.Message = "每条记录要按什么规则分类？"
	case "只解释", "实际发送":
		b.Action = "unsupported"
		b.Message = "无法执行这个动作，可以在本页试算。"
	case "缺字段":
		b.Title = ""
	case "已过期":
		return b, usage{}, modelError("RUN_EXPIRED")
	}
	if strings.HasPrefix(in.Prompt, "MODEL_") {
		return b, usage{}, modelError(in.Prompt)
	}
	return b, usage{13, 15, true}, nil
}
func (f *fixture) Build(ctx context.Context, in workContext, plan Brief) (artifact, usage, error) {
	if plan.Message != goodBrief().Message || plan.Action != "build" || len(plan.Steps) != 2 {
		return artifact{}, usage{}, modelError("MODEL_INVALID")
	}
	f.mu.Lock()
	f.builds = append(f.builds, in)
	f.mu.Unlock()
	if f.slow {
		if strings.Contains(in.Prompt, "分阶段") {
			time.Sleep(2750 * time.Millisecond)
		} else {
			time.Sleep(170 * time.Millisecond)
		}
	}
	title := "收集记录"
	if in.CurrentHTML != "" {
		title = "最新记录"
	}
	html := `<!doctype html><html lang="zh"><head><meta charset="utf-8"><title>作品</title><style>*{box-sizing:border-box}body{margin:20px;color:#202445;font:16px sans-serif}input,button{max-width:100%;margin:5px 1px;font-size:16px;padding:8px}</style></head><body>
 <h1>` + title + `</h1><label>名称<input id="value"></label><button id="add">添加</button><ol></ol>
 <script>
 const values=window.atomState?.read()||[];
 function render(){const list=document.querySelector('ol');list.replaceChildren();for(let text of values){let item=document.createElement('li');item.textContent=text;list.append(item)}}
 document.querySelector('#add').onclick=()=>{const field=document.querySelector('#value');values.push(field.value);window.atomState?.write(values);field.value='';render()};render()
 </script></body></html>`
	switch in.Prompt {
	case "超长":
		html = strings.Repeat("字", maxHTML)
	case "运行异常":
		html = strings.Replace(html, "<script>", "<script>throw Error('fixture');", 1)
	case "空作品":
		html = ""
	case "不变":
		html = in.CurrentHTML
	}
	return artifact{"已添加记录功能，请输入后核对条数。", html}, usage{19, 21, true}, nil
}

func TestBrowserServer(t *testing.T) {
	if os.Getenv("ATOM_BROWSER_TEST") != "1" {
		t.Skip("opt-in Playwright server")
	}
	db := isolatedStore(t)
	// This server is built only by go test. It has no live model or secrets.
	// Browser tests share one IP. Keep the visitor limit identical to the service.
	db.cfg.Limits.IP, db.cfg.Limits.Daily, db.cfg.Limits.Total = 160, 180, 200
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt)
	defer cancel()
	h := NewHTTP(ctx, db, &fixture{slow: true})
	srv := http.Server{Addr: "127.0.0.1:8787", Handler: h.Router(), ReadHeaderTimeout: 4 * time.Second}
	go db.Maintenance(ctx)
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	if e := srv.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		t.Fatal(e)
	}
	h.Wait()
}

type webClient struct {
	handler http.Handler
	cookie  string
}

func (c *webClient) send(t *testing.T, method, path string, in any, expected int, out any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if in != nil {
		raw, _ = json.Marshal(in)
	}
	req := httptest.NewRequest(method, testOrigin+path, strings.NewReader(string(raw)))
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	if w.Code != expected {
		t.Fatalf("%s %s expected %d got %d: %.250s", method, path, expected, w.Code, w.Body.String())
	}
	if w.Header().Get("X-Request-Id") == "" {
		t.Fatal("no request id")
	}
	if expected >= 400 && !strings.Contains(w.Body.String(), w.Header().Get("X-Request-Id")) {
		t.Fatal("error correlation")
	}
	if out != nil {
		if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
			t.Fatal(e)
		}
	}
	if cookies := w.Result().Cookies(); len(cookies) > 0 {
		v := cookies[0]
		if v.Name != cookieName || !v.Secure || !v.HttpOnly || v.Path != "/" || v.SameSite != http.SameSiteLaxMode || v.MaxAge != 2592000 {
			t.Fatal("wrong cookie policy")
		}
		c.cookie = v.Name + "=" + v.Value
	}
	return w
}
func (c *webClient) session(t *testing.T) Session {
	t.Helper()
	var s Session
	c.send(t, "POST", "/api/session", struct{}{}, 200, &s)
	return s
}
func (c *webClient) project(t *testing.T) Project {
	t.Helper()
	var p Project
	c.send(t, "POST", "/api/projects", CreateProject{uuid.NewString(), "独立测试"}, 201, &p)
	return p
}
func (c *webClient) generate(t *testing.T, h *HTTP, pid string, base int, prompt string) Run {
	t.Helper()
	var r Run
	path := "/api/projects/" + pid + "/runs"
	c.send(t, "POST", path, CreateRun{uuid.NewString(), &base, prompt}, 202, &r)
	h.Wait()
	c.send(t, "GET", path+"/"+r.ID, nil, 200, &r)
	if r.FinishedAt == nil {
		t.Fatal("no terminal time")
	}
	return r
}
func TestHTTPVersionIsolation(t *testing.T) {
	db := isolatedStore(t)
	f := &fixture{}
	h := NewHTTP(t.Context(), db, f)
	defer h.Wait()
	c := &webClient{handler: h.Router()}
	c.send(t, "GET", "/api/projects", nil, 401, nil)
	s := c.session(t)
	if !s.NewVisitor || !s.GenerationEnabled || s.Quota.Remaining != 16 || c.session(t).NewVisitor {
		t.Fatal("invalid session")
	}
	p := c.project(t)
	pid := p.ID
	path := "/api/projects/" + pid
	c.send(t, "POST", "/api/projects", CreateProject{p.CreateRequestID, " 独立测试 "}, 200, nil)
	c.send(t, "POST", "/api/projects", CreateProject{p.CreateRequestID, "另一个"}, 409, nil)
	var d Detail
	c.send(t, "GET", path, nil, 200, &d)
	if d.Project.CurrentVersion != 0 || d.Runs == nil || d.Versions == nil {
		t.Fatal("empty arrays and head")
	}
	r1 := c.generate(t, h, pid, 0, "初始要求")
	if r1.Status != "saved" || r1.ModelCalls != 2 || *r1.ResultVersion != 1 || *r1.InputTokens != 32 || *r1.OutputTokens != 36 {
		t.Fatalf("first result %+v", r1)
	}
	var v Version
	c.send(t, "GET", path+"/versions/1", nil, 200, &v)
	if digest(v.HTML) != v.ContentHash {
		t.Fatal("hash")
	}
	r2 := c.generate(t, h, pid, 1, "改动标题")
	if r2.Status != "saved" || *r2.ResultVersion != 2 || len(f.builds) != 2 || f.builds[1].CurrentHTML != v.HTML {
		t.Fatalf("handoff %+v", r2)
	}
	c.send(t, "POST", path+"/runs", CreateRun{r1.RequestID, new(int), r1.Prompt}, 200, nil)
	c.send(t, "POST", path+"/runs", CreateRun{r1.RequestID, new(int), "篡改输入"}, 409, nil)
	c.send(t, "POST", path+"/runs", CreateRun{uuid.NewString(), new(int), r1.Prompt}, 409, nil)
	c.send(t, "POST", path+"/restore", Restore{uuid.NewString(), 2, 2}, 400, nil)
	var restored VersionSummary
	op := Restore{uuid.NewString(), 2, 1}
	c.send(t, "POST", path+"/restore", op, 201, &restored)
	c.send(t, "POST", path+"/restore", op, 200, nil)
	if restored.Number != 3 || *restored.RestoredFrom != 1 || restored.ContentHash != v.ContentHash {
		t.Fatal("bad restore")
	}
	c.send(t, "POST", path+"/restore", Restore{uuid.NewString(), 2, 1}, 409, nil)
	c.send(t, "POST", path+"/restore", Restore{r1.RequestID, 3, 1}, 409, nil)
	c.send(t, "POST", path+"/runs", CreateRun{op.RequestID, new(int), "不同操作"}, 409, nil)
	c.send(t, "GET", path, nil, 200, &d)
	if len(d.Versions) != 3 || len(d.Runs) != 2 || d.Project.CurrentVersion != 3 || d.ActiveRunID != nil || d.Versions[0].Number != 3 {
		t.Fatal("timeline mismatch")
	}
	in, err := db.workInput(t.Context(), Run{ID: uuid.NewString(), ProjectID: pid, BaseVersion: 3})
	if err != nil || in.CurrentSummary != v.Summary || in.CurrentHTML != v.HTML {
		t.Fatal("missing content after restore")
	}
	other := &webClient{handler: c.handler}
	other.session(t)
	var list struct{ Items []Project }
	other.send(t, "GET", "/api/projects", nil, 200, &list)
	if len(list.Items) != 0 {
		t.Fatal("visitor isolation")
	}
	for _, suffix := range []string{"", "/versions/1", "/runs/" + r1.ID} {
		other.send(t, "GET", path+suffix, nil, 404, nil)
	}
	other.send(t, "POST", path+"/runs", CreateRun{uuid.NewString(), new(int), "test"}, 404, nil)
	other.send(t, "POST", path+"/restore", op, 404, nil)
	if c.session(t).Quota.Remaining != 14 || other.session(t).Quota.Remaining != 16 {
		t.Fatal("wrong remaining")
	}
	// A new pool must reuse the migration and identities, including after generation is switched off.
	cfg := db.cfg
	cfg.Enabled = false
	again, e := Open(t.Context(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer again.Close()
	c.handler = NewHTTP(t.Context(), again, &fixture{}).Router()
	if s := c.session(t); s.Quota.Remaining != 14 || s.GenerationEnabled {
		t.Fatal("reset after restart")
	}
	three := 3
	c.send(t, "POST", path+"/runs", CreateRun{uuid.NewString(), &three, "修改"}, 403, nil)
	c.send(t, "GET", path+"/versions/3", nil, 200, nil)
	c.send(t, "POST", path+"/restore", Restore{uuid.NewString(), 3, 2}, 201, nil)
	c.send(t, "POST", path+"/runs", CreateRun{r1.RequestID, new(int), r1.Prompt}, 200, nil)
	if c.session(t).Quota.Remaining != 14 {
		t.Fatal("read-only operation charged")
	}
}

func TestVisitorLimitUpgradeKeepsUsage(t *testing.T) {
	db := isolatedStore(t)
	next := db.cfg
	db.cfg.Limits.Visitor = 8
	h := NewHTTP(t.Context(), db, &fixture{})
	c := &webClient{handler: h.Router()}
	if c.session(t).Quota.Remaining != 8 {
		t.Fatal("old visitor allowance")
	}
	p := c.project(t)
	c.generate(t, h, p.ID, 0, "只解释")
	if c.session(t).Quota.Remaining != 7 {
		t.Fatal("first use")
	}
	reopened, err := Open(t.Context(), next)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	c.handler = NewHTTP(t.Context(), reopened, &fixture{}).Router()
	if s := c.session(t); s.NewVisitor || s.Quota.Remaining != 15 {
		t.Fatal("new limit must preserve previously counted requests")
	}
	c.send(t, "GET", "/api/projects/"+p.ID, nil, 200, nil)
}

func TestTerminalStates(t *testing.T) {
	db := isolatedStore(t)
	db.cfg.Limits.Visitor = 22
	f := &fixture{}
	h := NewHTTP(t.Context(), db, f)
	c := &webClient{handler: h.Router()}
	c.session(t)
	p := c.project(t)
	if a := c.generate(t, h, p.ID, 0, "补充规则"); a.Status != "needs_input" || a.ModelCalls != 1 || len(f.builds) != 0 {
		t.Fatal("clarification")
	}
	if a := c.generate(t, h, p.ID, 0, "按名称分"); a.Status != "saved" || len(f.builds[0].Clarifications) != 2 {
		t.Fatal("missing clarification")
	}
	for _, text := range []string{"只解释", "实际发送"} {
		if r := c.generate(t, h, p.ID, 1, text); r.Status != "unsupported" || r.ModelCalls != 1 || len(f.builds) != 1 {
			t.Fatal("premature generation")
		}
	}
	for _, code := range []string{"MODEL_AUTH", "MODEL_BALANCE", "MODEL_RATE_LIMIT", "MODEL_TIMEOUT", "MODEL_UNAVAILABLE", "MODEL_EMPTY", "MODEL_TRUNCATED", "MODEL_INVALID"} {
		r := c.generate(t, h, p.ID, 1, code)
		if r.Status != "failed" || r.ModelCalls != 1 || r.ErrorCode == nil || *r.ErrorCode != code || r.ResultVersion != nil {
			t.Fatalf("error %s", code)
		}
	}
	for _, in := range []string{"超长", "空作品", "缺字段", "不变"} {
		r := c.generate(t, h, p.ID, 1, in)
		want := "INVALID_ARTIFACT"
		if in == "缺字段" {
			want = "MODEL_INVALID"
		}
		if r.Status != "failed" || *r.ErrorCode != want || r.ResultVersion != nil {
			t.Fatalf("invalid output %s", in)
		}
	}
	// Trigger fires after snapshot INSERT, at head update. The transaction must roll back.
	if _, e := db.db.Exec(t.Context(), `CREATE FUNCTION reject_head() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test only'; END $$;
 CREATE TRIGGER reject_head BEFORE UPDATE OF current_version ON projects FOR EACH ROW EXECUTE FUNCTION reject_head()`); e != nil {
		t.Fatal(e)
	}
	r := c.generate(t, h, p.ID, 1, "保存失败")
	if r.Status != "failed" || r.ErrorCode == nil || *r.ErrorCode != "SAVE_FAILED" {
		t.Fatalf("save %+v", r)
	}
	var d Detail
	c.send(t, "GET", "/api/projects/"+p.ID, nil, 200, &d)
	if d.Project.CurrentVersion != 1 || len(d.Versions) != 1 || d.ActiveRunID != nil {
		t.Fatal("partial save")
	}
}
