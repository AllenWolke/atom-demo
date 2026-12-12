package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type HTTP struct {
	root    context.Context
	db      *Store
	model   generator
	workers sync.WaitGroup
	mu      sync.Mutex
	windows map[string]rateWindow
}
type rateWindow struct {
	start time.Time
	count int
}

func NewHTTP(ctx context.Context, store *Store, model generator) *HTTP {
	return &HTTP{root: ctx, db: store, model: model, windows: make(map[string]rateWindow)}
}
func (s *HTTP) Wait() { s.workers.Wait() }
func (s *HTTP) allow(action, ip string, limit int) bool {
	key := digest(action + ip)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.windows) > 4096 {
		for k, v := range s.windows {
			if now.Sub(v.start) >= time.Minute {
				delete(s.windows, k)
			}
		}
		if len(s.windows) > 8192 {
			return false
		}
	}
	r := s.windows[key]
	if now.Sub(r.start) >= time.Minute {
		r = rateWindow{start: now}
	}
	r.count++
	s.windows[key] = r
	return r.count <= limit
}

func (s *HTTP) Router() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.RedirectTrailingSlash = false
	router.RedirectFixedPath = false
	router.Use(func(c *gin.Context) {
		c.Header("X-Request-Id", uuid.NewString())
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		c.Header("Cache-Control", "no-store")
		defer func() {
			if recover() != nil {
				slog.Error("request failed", "requestId", c.Writer.Header().Get("X-Request-Id"))
				abort(c, fail(500, "INTERNAL", "请求未能完成，请稍后重试。"))
			}
		}()
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	router.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/readyz", func(c *gin.Context) {
		if s.db.Ready(c.Request.Context()) != nil {
			abort(c, unavailable)
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})
	api := router.Group("/api")
	api.Use(s.guard)
	api.POST("/session", s.session)
	api.GET("/projects", s.list)
	api.POST("/projects", s.create)
	api.GET("/projects/:id", s.project)
	api.POST("/projects/:id/runs", s.submit)
	api.GET("/projects/:id/runs/:runId", s.readRun)
	api.GET("/projects/:id/versions/:n", s.readVersion)
	api.POST("/projects/:id/restore", s.restore)
	router.NoRoute(s.static)
	return router
}

func (s *HTTP) static(c *gin.Context) {
	if c.Request.Method != "GET" && c.Request.Method != "HEAD" {
		abort(c, notFound)
		return
	}
	name := c.Request.URL.Path
	if name == "/" {
		name = "/index.html"
	}
	if name != "/index.html" && !strings.HasPrefix(name, "/_next/static/") && name != "/mark.svg" && name != "/favicon.ico" {
		abort(c, notFound)
		return
	}
	rel := strings.TrimPrefix(name, "/")
	if strings.ContainsAny(rel, "\\:") || strings.Contains(rel, "..") || !filepath.IsLocal(rel) {
		abort(c, notFound)
		return
	}
	path := filepath.Join(s.db.cfg.StaticDir, filepath.FromSlash(rel))
	st, er := os.Stat(path)
	if er != nil || !st.Mode().IsRegular() {
		abort(c, notFound)
		return
	}
	// srcdoc inherits the parent CSP, and receives a second, stricter preview CSP.
	c.Header("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; frame-src 'self' about:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	if strings.HasPrefix(name, "/_next/static/") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	}
	c.File(path)
}

func abort(c *gin.Context, err error) {
	var p *problem
	if !errors.As(err, &p) {
		var dbErr *pgconn.PgError
		if errors.As(err, &dbErr) {
			slog.Warn("database request failed", "state", dbErr.Code)
		}
		p = unavailable
	}
	if p.Retry > 0 {
		c.Header("Retry-After", strconv.Itoa(p.Retry))
	}
	c.AbortWithStatusJSON(p.Status, gin.H{"code": p.Code, "message": p.Message, "requestId": c.Writer.Header().Get("X-Request-Id")})
}
func parse(c *gin.Context, to any) bool {
	b, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBody))
	if e != nil {
		var big *http.MaxBytesError
		if errors.As(e, &big) {
			abort(c, fail(413, "PAYLOAD_TOO_LARGE", "请求内容过长。"))
		} else {
			abort(c, invalid)
		}
		return false
	}
	b = bytes.TrimSpace(b)
	if len(b) < 2 || b[0] != '{' || !utf8.Valid(b) {
		abort(c, invalid)
		return false
	}
	// All request schemas are flat. Reject ambiguous duplicate keys and JSON
	// field names that encoding/json would otherwise accept case-insensitively.
	if !exactFields(b, to) {
		abort(c, invalid)
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(to) != nil || dec.Decode(new(any)) != io.EOF {
		abort(c, invalid)
		return false
	}
	return true
}
func exactFields(data []byte, to any) bool {
	var names []string
	switch to.(type) {
	case *CreateProject:
		names = []string{"requestId", "name"}
	case *CreateRun:
		names = []string{"requestId", "baseVersion", "prompt"}
	case *Restore:
		names = []string{"requestId", "baseVersion", "targetVersion"}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if first, err := dec.Token(); err != nil || first != json.Delim('{') {
		return false
	}
	unread := make(map[string]bool, len(names))
	for _, name := range names {
		unread[name] = true
	}
	for dec.More() {
		token, err := dec.Token()
		name, ok := token.(string)
		if err != nil || !ok || !unread[name] {
			return false
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return false
		}
		delete(unread, name)
	}
	return len(unread) == 0
}
func requestID(c *gin.Context, id *string) bool {
	if !validID(*id) {
		abort(c, invalid)
		return false
	}
	*id = strings.ToLower(*id)
	c.Header("X-Request-Id", *id)
	return true
}
func (s *HTTP) clientIP(c *gin.Context) string {
	peer, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		peer = c.Request.RemoteAddr
	}
	// Only consider the nearest proxy-provided hop on the managed platform.
	if s.db.cfg.Render {
		if p := net.ParseIP(peer); p != nil && (p.IsPrivate() || p.IsLoopback()) {
			chain := strings.Split(c.GetHeader("X-Forwarded-For"), ",")
			if addr := net.ParseIP(strings.TrimSpace(chain[len(chain)-1])); addr != nil {
				return addr.String()
			}
		}
	}
	if p := net.ParseIP(peer); p != nil {
		return p.String()
	}
	return "unknown"
}
func (s *HTTP) guard(c *gin.Context) {
	if c.Request.Method == http.MethodPost {
		if c.GetHeader("Origin") != s.db.cfg.Origin {
			abort(c, fail(403, "ORIGIN_DENIED", "请使用工作台原网址。"))
			return
		}
		kind, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || kind != "application/json" {
			abort(c, fail(415, "UNSUPPORTED_MEDIA_TYPE", "请求需要 JSON 格式。"))
			return
		}
	}
	if c.FullPath() != "/api/session" {
		token, _ := c.Cookie(cookieName)
		v, e := s.db.identify(c.Request.Context(), token)
		if e != nil {
			abort(c, e)
			return
		}
		c.Set("visitor", v.id)
	}
	if pid := c.Param("id"); pid != "" && !validID(pid) {
		abort(c, invalid)
		return
	}
	c.Next()
}
func (s *HTTP) session(c *gin.Context) {
	if !parse(c, &struct{}{}) {
		return
	}
	ip := s.clientIP(c)
	ctx := c.Request.Context()
	token, _ := c.Cookie(cookieName)
	v, e := s.db.identify(ctx, token)
	fresh := errors.Is(e, noSession)
	if fresh {
		if !s.allow("visit", ip, 30) {
			abort(c, &problem{429, "TOO_MANY_REQUESTS", "访问频繁，请稍后再试。", 60})
			return
		}
		v, token, e = s.db.newVisitor(ctx)
	}
	if e != nil {
		abort(c, e)
		return
	}
	q, e := s.db.quota(ctx, v.id, ip)
	if e != nil {
		abort(c, e)
		return
	}
	if fresh {
		http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Expires: v.expires, MaxAge: int(cookieLife.Seconds())})
	}
	c.JSON(200, Session{NewVisitor: fresh, ExpiresAt: v.expires, GenerationEnabled: s.db.cfg.CanGenerate(), Quota: q})
}

func (s *HTTP) list(c *gin.Context) {
	items, err := s.db.projects(c.Request.Context(), c.GetString("visitor"))
	if err != nil {
		abort(c, err)
		return
	}
	c.JSON(200, gin.H{"items": items})
}
func (s *HTTP) create(c *gin.Context) {
	var in CreateProject
	if !parse(c, &in) || !requestID(c, &in.RequestID) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !validText(in.Name, 60) {
		abort(c, invalid)
		return
	}
	v := c.GetString("visitor")
	if !s.allow("new", v, 30) {
		abort(c, &problem{429, "TOO_MANY_REQUESTS", "创建过于频繁，请稍后再试。", 60})
		return
	}
	p, created, err := s.db.create(c.Request.Context(), v, in)
	if err != nil {
		abort(c, err)
		return
	}
	if created {
		c.JSON(201, p)
	} else {
		c.JSON(200, p)
	}
}
func (s *HTTP) project(c *gin.Context) {
	detail, err := s.db.detail(c.Request.Context(), c.GetString("visitor"), c.Param("id"))
	if err != nil {
		abort(c, err)
		return
	}
	c.JSON(200, detail)
}
func (s *HTTP) submit(c *gin.Context) {
	var in CreateRun
	if !parse(c, &in) || !requestID(c, &in.RequestID) {
		return
	}
	in.Prompt = strings.TrimSpace(in.Prompt)
	if !validText(in.Prompt, 2000) || in.BaseVersion == nil || *in.BaseVersion < 0 || *in.BaseVersion > 2147483647 {
		abort(c, invalid)
		return
	}
	v := c.GetString("visitor")
	r, created, err := s.db.accept(c.Request.Context(), v, s.clientIP(c), c.Param("id"), in)
	if err != nil {
		abort(c, err)
		return
	}
	if !created {
		c.JSON(200, r)
		return
	}
	s.workers.Add(1)
	go func() { defer s.workers.Done(); s.db.process(s.root, job{run: r, visitor: v}, s.model) }()
	c.JSON(202, r)
}
func (s *HTTP) readRun(c *gin.Context) {
	rid := c.Param("runId")
	if !validID(rid) {
		abort(c, invalid)
		return
	}
	r, err := s.db.run(c.Request.Context(), c.GetString("visitor"), c.Param("id"), rid)
	if err != nil {
		abort(c, err)
		return
	}
	c.JSON(200, r)
}
func (s *HTTP) readVersion(c *gin.Context) {
	n, err := strconv.Atoi(c.Param("n"))
	if err != nil || n <= 0 || n > 2147483647 || strconv.Itoa(n) != c.Param("n") {
		abort(c, invalid)
		return
	}
	v, err := s.db.version(c.Request.Context(), c.GetString("visitor"), c.Param("id"), n)
	if err != nil {
		abort(c, err)
		return
	}
	c.JSON(200, v)
}
func (s *HTTP) restore(c *gin.Context) {
	var in Restore
	if !parse(c, &in) || !requestID(c, &in.RequestID) {
		return
	}
	if in.TargetVersion < 1 || in.BaseVersion < 2 || in.TargetVersion >= in.BaseVersion || in.BaseVersion > 2147483647 {
		abort(c, fail(400, "INVALID_TARGET", "请选择比当前版本更早的版本。"))
		return
	}
	v, created, err := s.db.restore(c.Request.Context(), c.GetString("visitor"), c.Param("id"), in)
	if err != nil {
		abort(c, err)
		return
	}
	if created {
		c.JSON(201, v)
	} else {
		c.JSON(200, v)
	}
}
