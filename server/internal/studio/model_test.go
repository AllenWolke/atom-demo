package studio

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testHTML = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>记录</title><style>body{margin:20px}</style></head><body><button>试用</button><script>document.querySelector('button').onclick=()=>document.body.append('完成')</script></body></html>`

type probeTransport func(*http.Request) (*http.Response, error)

func (fn probeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestModelAccessProbe(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		listed bool
	}{
		{200, `{"data":[{"id":"other"},{"id":"` + ModelID + `"}]}`, true},
		{200, `{"data":[{"id":"other"}]}`, false}, {200, "invalid", false},
		{401, "invalid", false}, {403, "invalid", false}, {307, "redirect", false},
	} {
		c := modelClient()
		count := 0
		c.Transport = probeTransport(func(r *http.Request) (*http.Response, error) {
			count++
			if r.URL.String() != "https://api.deepseek.com/models" || r.Method != "GET" || r.Body != nil || r.Header.Get("Authorization") != "Bearer test" {
				t.Fatal("unexpected probe request")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		if code, listed := listModels(t.Context(), c, "test"); code != tc.status || listed != tc.listed || count != 1 {
			t.Fatalf("probe status=%d listed=%t calls=%d", code, listed, count)
		}
	}
}

func goodBrief() Brief {
	return Brief{Action: "build", Title: "测试作品", Message: "用文字添加一项。", Steps: []string{"输入文字", "点击添加后核对条数。"}, Preserve: []string{}}
}

func TestChatProtocolAndFailureMapping(t *testing.T) {
	const current = "prior-source-marker"
	for _, tc := range []struct {
		name          string
		status        int
		payload, code string
	}{
		{"auth", 401, "private", "MODEL_AUTH"}, {"forbidden", 403, "private", "MODEL_AUTH"},
		{"balance", 402, "private", "MODEL_BALANCE"}, {"rate", 429, "private", "MODEL_RATE_LIMIT"},
		{"timeout", 504, "private", "MODEL_TIMEOUT"}, {"unavailable", 503, "private", "MODEL_UNAVAILABLE"},
		{"upstream-invalid", 422, "private", "MODEL_INVALID"}, {"empty", 200, "", "MODEL_EMPTY"},
		{"bad-object", 200, "not-a-response", "MODEL_INVALID"}, {"no-choice", 200, `{"choices":[]}`, "MODEL_EMPTY"},
		{"truncated", 200, `{"choices":[{"finish_reason":"length","message":{"content":"{}"}}]}`, "MODEL_TRUNCATED"},
		{"missing-text", 200, `{"choices":[{"finish_reason":"stop","message":{"content":"  "}}]}`, "MODEL_EMPTY"},
		{"bad-json", 200, `{"choices":[{"finish_reason":"stop","message":{"content":"no"}}]}`, "MODEL_INVALID"},
		{"extra", 200, `{"choices":[{"finish_reason":"stop","message":{"content":"{} {}"}}]}`, "MODEL_INVALID"},
		{"secret", 200, `{"choices":[{"finish_reason":"stop","message":{"content":"unit-simulated-value"}}]}`, "MODEL_INVALID"},
		{"timeout-local", 200, "", "MODEL_TIMEOUT"}, {"ok", 200, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer unit-simulated-value" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("incorrect request headers")
				}
				var req struct {
					Model    string
					Messages []struct {
						Role    string
						Content string
					}
					Max      int `json:"max_tokens"`
					Thinking struct{ Type string }
					Response struct{ Type string } `json:"response_format"`
				}
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != ModelID || len(req.Messages) != 2 || req.Max != 600 || req.Thinking.Type != "disabled" || req.Response.Type != "json_object" {
					t.Error("unexpected wire format")
					return
				}
				if strings.Contains(req.Messages[1].Content, current) || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
					t.Error("input separation")
				}
				if tc.name == "timeout-local" {
					time.Sleep(150 * time.Millisecond)
					return
				}
				w.WriteHeader(tc.status)
				if tc.name == "ok" {
					b, _ := json.Marshal(goodBrief())
					fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}],"usage":{"prompt_tokens":12,"completion_tokens":18}}`, b)
				} else {
					_, _ = w.Write([]byte(tc.payload))
				}
			}))
			defer server.Close()
			model := &deepSeek{key: "unit-simulated-value", client: server.Client(), endpoint: server.URL}
			if tc.name == "timeout-local" {
				model.client.Timeout = 60 * time.Millisecond
			}
			br, u, err := model.Plan(t.Context(), workContext{Prompt: "试用", CurrentHTML: current})
			if tc.code != "" {
				if err == nil || err.Error() != tc.code {
					t.Fatalf("error %v", err)
				}
			} else if err != nil || !br.valid() || u != (usage{12, 18, true}) {
				t.Errorf("unexpected result %v %v", u, err)
			}
			if calls.Load() != 1 {
				t.Fatalf("attempts %d", calls.Load())
			}
		})
	}
}
func TestArtifactAndBriefBoundaries(t *testing.T) {
	if !validArtifact(testHTML) {
		t.Fatal("valid HTML denied")
	}
	for _, bad := range []string{"", "<h1>only</h1>", strings.TrimSuffix(testHTML, "</html>"), strings.Replace(testHTML, "记录", strings.Repeat("花", maxHTML/3), 1), strings.Replace(testHTML, "script>document", "script>localStorage.setItem('sample','x');document", 1)} {
		if validArtifact(bad) {
			t.Error("invalid source allowed")
		}
	}
	for _, bad := range []string{`<script src="/x"></script>`, `<img src="https://example.invalid/img">`, `<form action="/"></form>`, `<meta http-equiv="refresh">`, `<iframe></iframe>`, `<object></object>`, `<style>@import 'extra';</style>`, `<script>fetch('/hello')</script>`} {
		if validArtifact(strings.Replace(testHTML, "</body>", bad+"</body>", 1)) {
			t.Errorf("allowed external dependency: %s", bad)
		}
	}
	if (Brief{Action: "build"}).valid() {
		t.Error("empty brief accepted")
	}
	if validText("  ", 1) || !validText("😀", 1) || validText("中文", 1) || validText("a\x00", 10) {
		t.Fatal("unicode boundary")
	}
	if validID("abc") {
		t.Error("invalid uuid")
	}
}
func TestQuotaKeysAndMidnight(t *testing.T) {
	s := &Store{cfg: Config{Salt: "unit-local-only", Limits: defaultLimits()}}
	now := time.Date(2026, 1, 1, 15, 59, 59, 0, time.UTC)
	a, reset := s.buckets(now, "visitor", "127.0.0.1")
	b, _ := s.buckets(now.Add(time.Second), "visitor", "127.0.0.1")
	if reset.Sub(now) != time.Second || a[2].key == b[2].key || a[3].key == b[3].key || a[0] != b[0] || len(a[2].key) != 64 {
		t.Fatal("Beijing boundary")
	}
}
func TestVisitorLimitConfiguration(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("QUOTA_SALT", "unit-synthetic-enough")
	t.Setenv("APP_ORIGIN", "https://studio.example.com")
	t.Setenv("PORT", "8080")
	t.Setenv("GENERATION_ENABLED", "false")
	for _, key := range []string{"VISITOR_DAILY_LIMIT", "IP_DAILY_LIMIT", "GLOBAL_DAILY_LIMIT", "GLOBAL_TOTAL_LIMIT"} {
		t.Setenv(key, "")
	}
	config, err := LoadConfig()
	if err != nil || config.Limits != (Limits{16, 24, 40, 120}) {
		t.Fatalf("unexpected default limits: %+v (%v)", config.Limits, err)
	}
	t.Setenv("VISITOR_DAILY_LIMIT", "12")
	if config, err = LoadConfig(); err != nil || config.Limits.Visitor != 12 {
		t.Fatal("override ignored")
	}
	t.Setenv("VISITOR_DAILY_LIMIT", "0")
	if _, err = LoadConfig(); err == nil {
		t.Fatal("accepted invalid override")
	}
}

func TestConfigSafety(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("QUOTA_SALT", "unit-synthetic-enough")
	t.Setenv("APP_ORIGIN", "")
	t.Setenv("RENDER", "true")
	t.Setenv("RENDER_EXTERNAL_URL", "https://example.onrender.com")
	t.Setenv("DEEPSEEK_API_KEY", "")
	t.Setenv("GENERATION_ENABLED", "true")
	if _, e := LoadConfig(); e == nil {
		t.Fatal("live configuration without a key")
	}
	t.Setenv("GENERATION_ENABLED", "false")
	c, e := LoadConfig()
	if e != nil || c.CanGenerate() || c.Origin != "https://example.onrender.com" {
		t.Fatal("read-only service")
	}
	t.Setenv("APP_ORIGIN", "http://example.org")
	if _, e := LoadConfig(); e == nil {
		t.Fatal("insecure origin")
	}
}
