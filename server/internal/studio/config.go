package studio

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Limits struct{ Visitor, IP, Daily, Total int }

func defaultLimits() Limits {
	return Limits{Visitor: 16, IP: 24, Daily: 40, Total: 120}
}

type Config struct {
	DatabaseURL, Origin, Key, Salt, StaticDir, Port string
	Enabled, Render                                 bool
	Limits                                          Limits
}

func (cfg Config) CanGenerate() bool { return cfg.Enabled && cfg.Key != "" }
func LoadConfig() (Config, error) {
	get := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	cfg := Config{DatabaseURL: get("DATABASE_URL"), Origin: strings.TrimRight(get("APP_ORIGIN"), "/"), Key: get("DEEPSEEK_API_KEY"), Salt: get("QUOTA_SALT"), StaticDir: get("STATIC_DIR"), Port: get("PORT"), Enabled: get("GENERATION_ENABLED") == "true", Render: get("RENDER") == "true", Limits: defaultLimits()}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if _, e := strconv.ParseUint(cfg.Port, 10, 16); e != nil {
		return cfg, errors.New("invalid PORT")
	}
	if cfg.StaticDir == "" {
		cfg.StaticDir = "../web/out"
	}
	if cfg.Origin == "" && cfg.Render {
		cfg.Origin = strings.TrimRight(get("RENDER_EXTERNAL_URL"), "/")
	}
	if cfg.Origin == "" && !cfg.Render {
		cfg.Origin = "http://localhost:" + cfg.Port
	}
	u, e := url.Parse(cfg.Origin)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || !(u.Scheme == "https" || (!cfg.Render && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return cfg, errors.New("invalid APP_ORIGIN")
	}
	if cfg.DatabaseURL == "" || len(cfg.Salt) < 16 {
		return cfg, errors.New("DATABASE_URL and a random QUOTA_SALT (16+ bytes) are required")
	}
	if !cfg.Render && cfg.Key == "" && cfg.Enabled && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") {
		keyPath := get("DEEPSEEK_KEY_FILE")
		if keyPath == "" {
			keyPath = "../deepseek.key"
		}
		if b, e := os.ReadFile(keyPath); e == nil {
			cfg.Key = strings.TrimSpace(string(b))
		}
	}
	if cfg.Enabled && cfg.Key == "" {
		return cfg, errors.New("generation enabled but no DEEPSEEK_API_KEY")
	}
	for name, p := range map[string]*int{"VISITOR_DAILY_LIMIT": &cfg.Limits.Visitor, "IP_DAILY_LIMIT": &cfg.Limits.IP, "GLOBAL_DAILY_LIMIT": &cfg.Limits.Daily, "GLOBAL_TOTAL_LIMIT": &cfg.Limits.Total} {
		if raw := get(name); raw != "" {
			v, e := strconv.Atoi(raw)
			if e != nil || v < 1 || v > 1000000 {
				return cfg, fmt.Errorf("invalid %s", name)
			}
			*p = v
		}
	}
	return cfg, nil
}
