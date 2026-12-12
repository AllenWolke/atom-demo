package studio

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/google/uuid"
	"strings"
	"time"
	"unicode/utf8"
)

const ModelID = "deepseek-flash"
const cookieName = "__Host-atom_sid"
const cookieLife = 30 * 24 * time.Hour
const maxHTML = 48 * 1024
const maxBody = 16 * 1024
const runTTL = 2 * time.Minute

type Quota struct {
	Remaining         int       `json:"remaining"`
	ResetsAt          time.Time `json:"resetsAt"`
	LifetimeExhausted bool      `json:"lifetimeExhausted"`
}
type Session struct {
	NewVisitor        bool      `json:"newVisitor"`
	ExpiresAt         time.Time `json:"expiresAt"`
	GenerationEnabled bool      `json:"generationEnabled"`
	Quota             Quota     `json:"quota"`
}
type Project struct {
	ID              string    `json:"id"`
	CreateRequestID string    `json:"createRequestId"`
	Name            string    `json:"name"`
	CurrentVersion  int       `json:"currentVersion"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
type Detail struct {
	Project     Project          `json:"project"`
	Runs        []Run            `json:"runs"`
	Versions    []VersionSummary `json:"versions"`
	ActiveRunID *string          `json:"activeRunId"`
}
type Brief struct {
	Action   string   `json:"action"`
	Title    string   `json:"title"`
	Steps    []string `json:"steps"`
	Preserve []string `json:"preserve"`
	Message  string   `json:"message"`
}
type Run struct {
	ID            string     `json:"id"`
	ProjectID     string     `json:"projectId"`
	RequestID     string     `json:"requestId"`
	BaseVersion   int        `json:"baseVersion"`
	Prompt        string     `json:"prompt"`
	Status        string     `json:"status"`
	Brief         *Brief     `json:"brief"`
	ErrorCode     *string    `json:"errorCode"`
	ResultVersion *int       `json:"resultVersion"`
	Model         string     `json:"model"`
	ModelCalls    int        `json:"modelCalls"`
	InputTokens   *int       `json:"inputTokens"`
	OutputTokens  *int       `json:"outputTokens"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	FinishedAt    *time.Time `json:"finishedAt"`
}
type VersionSummary struct {
	ProjectID    string    `json:"projectId"`
	Number       int       `json:"number"`
	RequestID    string    `json:"requestId"`
	ParentNumber *int      `json:"parentNumber"`
	RestoredFrom *int      `json:"restoredFrom"`
	Summary      string    `json:"summary"`
	ContentHash  string    `json:"contentHash"`
	CreatedAt    time.Time `json:"createdAt"`
}
type Version struct {
	VersionSummary
	HTML string `json:"html"`
}

type CreateProject struct {
	RequestID string `json:"requestId"`
	Name      string `json:"name"`
}
type CreateRun struct {
	RequestID   string `json:"requestId"`
	BaseVersion *int   `json:"baseVersion"`
	Prompt      string `json:"prompt"`
}
type Restore struct {
	RequestID     string `json:"requestId"`
	BaseVersion   int    `json:"baseVersion"`
	TargetVersion int    `json:"targetVersion"`
}
type problem struct {
	Status  int
	Code    string
	Message string
	Retry   int
}

func (p *problem) Error() string { return p.Code }
func fail(status int, code, msg string) *problem {
	return &problem{Status: status, Code: code, Message: msg}
}

var (
	invalid     = fail(400, "INVALID_INPUT", "请检查输入内容和版本号。")
	noSession   = fail(401, "SESSION_REQUIRED", "浏览器身份已过期，请重新进入。")
	notFound    = fail(404, "NOT_FOUND", "未找到该项目或版本。")
	conflict    = fail(409, "VERSION_CONFLICT", "项目已有新版本，请加载后再试。")
	mismatch    = fail(409, "IDEMPOTENCY_MISMATCH", "操作编号已用于其他内容，请核对原操作。")
	busy        = fail(409, "PROJECT_BUSY", "这个项目有任务在进行，请先查看进度。")
	disabled    = fail(403, "GENERATION_DISABLED", "暂时无法生成，已有作品仍可查看、恢复与下载。")
	unavailable = fail(503, "UNAVAILABLE", "服务暂时不可用，稍后再试。")
	errStale    = errors.New("stale project")
)

func isActive(s string) bool {
	return s == "accepted" || s == "planning" || s == "generating" || s == "checking"
}
func digest(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func validID(id string) bool { return len(id) == 36 && uuid.Validate(id) == nil }
func validText(s string, n int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n
}
func clean(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}
