package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type modelError string

func (e modelError) Error() string { return string(e) }

type deepSeek struct {
	client   *http.Client
	key      string
	endpoint string
}

func NewDeepSeek(key string) generator {
	return &deepSeek{client: modelClient(), key: key, endpoint: "https://api.deepseek.com/chat/completions"}
}

func modelClient() *http.Client {
	return &http.Client{Timeout: 112 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// CheckModelAccess runs once on a cloud boot. It never submits a completion,
// affects readiness, or records provider responses or credential material.
func CheckModelAccess(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	status, listed := listModels(ctx, modelClient(), key)
	slog.Info("model access check", "httpStatus", status, "modelListed", listed, "formatOK", strings.HasPrefix(key, "sk-") && len(key) > 18 && !strings.ContainsAny(key, " \n\t\r"))
}

func listModels(ctx context.Context, client *http.Client, key string) (int, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.deepseek.com/models", nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		var models struct{ Data []struct{ ID string } }
		if json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&models) == nil {
			for _, m := range models.Data {
				if m.ID == ModelID {
					return resp.StatusCode, true
				}
			}
		}
	}
	return resp.StatusCode, false
}

type completion struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Finish string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		Input  int `json:"prompt_tokens"`
		Output int `json:"completion_tokens"`
	} `json:"usage"`
}

func (m *deepSeek) call(ctx context.Context, sys string, input any, limit int, out any) (u usage, err error) {
	payload, e := json.Marshal(input)
	if e != nil {
		return u, modelError("MODEL_INVALID")
	}
	request := map[string]any{
		"model": ModelID, "max_tokens": limit, "response_format": map[string]string{"type": "json_object"},
		"thinking": map[string]string{"type": "disabled"}, "stream": false,
		"messages": []map[string]string{{"role": "system", "content": sys}, {"role": "user", "content": string(payload)}},
	}
	body, e := json.Marshal(request)
	if e != nil {
		return u, modelError("MODEL_INVALID")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoint, bytes.NewReader(body))
	if e != nil {
		return u, modelError("MODEL_UNAVAILABLE")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.key)
	resp, e := m.client.Do(req)
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) || ctx.Err() != nil {
			return u, modelError("MODEL_TIMEOUT")
		}
		return u, modelError("MODEL_UNAVAILABLE")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slog.Warn("model request unsuccessful", "httpStatus", resp.StatusCode)
	}
	switch resp.StatusCode {
	case 200:
	case 401, 403:
		return u, modelError("MODEL_AUTH")
	case 402:
		return u, modelError("MODEL_BALANCE")
	case 429:
		return u, modelError("MODEL_RATE_LIMIT")
	case 408, 504:
		return u, modelError("MODEL_TIMEOUT")
	case 400, 422:
		return u, modelError("MODEL_INVALID")
	default:
		return u, modelError("MODEL_UNAVAILABLE")
	}
	var result completion
	data, e := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if e != nil {
		return u, modelError("MODEL_UNAVAILABLE")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return u, modelError("MODEL_EMPTY")
	}
	if json.Unmarshal(data, &result) != nil {
		return u, modelError("MODEL_INVALID")
	}
	if d := result.Usage; d != nil && d.Input >= 0 && d.Output >= 0 && d.Input < 10000000 && d.Output < 10000000 {
		u = usage{d.Input, d.Output, true}
	}
	if len(result.Choices) == 0 {
		return u, modelError("MODEL_EMPTY")
	}
	choice := result.Choices[0]
	if choice.Finish == "length" {
		return u, modelError("MODEL_TRUNCATED")
	}
	if choice.Finish != "stop" {
		return u, modelError("MODEL_INVALID")
	}
	value := strings.TrimSpace(choice.Message.Content)
	if value == "" {
		return u, modelError("MODEL_EMPTY")
	}
	if strings.Contains(value, m.key) && m.key != "" {
		return u, modelError("MODEL_INVALID")
	}
	dec := json.NewDecoder(strings.NewReader(value))
	dec.DisallowUnknownFields()
	if e = dec.Decode(out); e != nil || dec.Decode(new(any)) != io.EOF {
		return u, modelError("MODEL_INVALID")
	}
	return u, nil
}
func (b Brief) valid() bool {
	if b.Action != "build" && b.Action != "clarify" && b.Action != "unsupported" {
		return false
	}
	if !validText(b.Title, 80) || !validText(b.Message, 300) || b.Steps == nil || b.Preserve == nil || len(b.Steps) > 6 || len(b.Preserve) > 6 {
		return false
	}
	if b.Action == "build" && len(b.Steps) == 0 {
		return false
	}
	for _, list := range [][]string{b.Steps, b.Preserve} {
		for _, s := range list {
			if !validText(s, 160) {
				return false
			}
		}
	}
	return true
}

func (m *deepSeek) Plan(ctx context.Context, in workContext) (b Brief, u usage, err error) {
	// Planning gets the current scope, not previous code disguised as user instructions.
	in.CurrentHTML = ""
	stepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	u, err = m.call(stepCtx, planningPrompt, in, 600, &b)
	return
}
func (m *deepSeek) Build(ctx context.Context, in workContext, b Brief) (file artifact, u usage, err error) {
	input := struct {
		workContext
		Plan Brief `json:"plan"`
	}{in, b}
	u, err = m.call(ctx, buildingPrompt, input, 6000, &file)
	return
}

var externalCSS = regexp.MustCompile(`(?i)@import\b|url\s*\(\s*['"]?\s*(https?:|//|file:|javascript:)`)
var prohibitedJS = regexp.MustCompile(`(?i)\b(fetch|XMLHttpRequest|WebSocket|EventSource|sendBeacon|importScripts|eval|import)\s*\(|\b(window|document|top|parent)\s*\.\s*(open|location|cookie|postMessage)\b|\blocation\s*(=|\.\s*(href|assign|replace))|\b(localStorage|sessionStorage|indexedDB)\b`)
var disallowed = map[string]bool{"base": true, "iframe": true, "object": true, "embed": true, "frame": true, "frameset": true, "link": true, "applet": true, "portal": true}

func validArtifact(s string) bool {
	if !validText(s, maxHTML) || len(s) > maxHTML {
		return false
	}
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "<!doctype html") || !strings.HasSuffix(lower, "</html>") || !strings.Contains(lower, "</body>") {
		return false
	}
	t := html.NewTokenizer(strings.NewReader(s))
	var inScript, inStyle, hasBody, hasTitle, hasScript bool
	for {
		switch t.Next() {
		case html.ErrorToken:
			return t.Err() == io.EOF && hasBody && hasTitle && hasScript && !inScript && !inStyle
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := t.Token()
			if disallowed[tag.Data] {
				return false
			}
			switch tag.Data {
			case "script":
				inScript = true
			case "body":
				hasBody = true
			case "title":
				hasTitle = true
			case "style":
				inStyle = true
			}
			for _, a := range tag.Attr {
				k := strings.ToLower(a.Key)
				v := strings.ToLower(strings.TrimSpace(a.Val))
				switch k {
				case "src", "href", "poster", "xlink:href":
					if tag.Data == "script" || !(strings.HasPrefix(v, "#") || strings.HasPrefix(v, "data:image/")) {
						return false
					}
				case "srcset", "action", "formaction", "srcdoc", "http-equiv", "ping", "target", "background":
					return false
				case "style":
					if externalCSS.MatchString(v) {
						return false
					}
				}
				if strings.HasPrefix(k, "on") && prohibitedJS.MatchString(v) {
					return false
				}
			}
		case html.EndTagToken:
			tag, _ := t.TagName()
			switch string(tag) {
			case "script":
				inScript = false
			case "style":
				inStyle = false
			}
		case html.TextToken:
			text := strings.TrimSpace(string(t.Text()))
			if inScript && text != "" {
				hasScript = true
				if prohibitedJS.MatchString(text) {
					return false
				}
			}
			if inStyle && externalCSS.MatchString(text) {
				return false
			}
		}
	}
}
