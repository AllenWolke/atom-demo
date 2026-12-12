package main

import (
	"atomstudio/internal/studio"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func run() error {
	cfg, err := studio.LoadConfig()
	if err != nil {
		return err
	}
	root, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	conn, stop := context.WithTimeout(root, 35*time.Second)
	defer stop()
	var db *studio.Store
	for attempt := 1; attempt <= 3; attempt++ {
		db, err = studio.Open(conn, cfg)
		if err == nil {
			break
		}
		if conn.Err() != nil || attempt == 3 {
			return errors.New("database or schema unavailable")
		}
		time.Sleep(time.Second * time.Duration(attempt))
	}
	stop()
	defer db.Close()
	app := studio.NewHTTP(root, db, studio.NewDeepSeek(cfg.Key))
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: app.Router(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 65 * time.Second, MaxHeaderBytes: 32 * 1024}
	go db.Maintenance(root)
	if cfg.Render && cfg.CanGenerate() {
		go studio.CheckModelAccess(root, cfg.Key)
	}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("studio starting", "port", cfg.Port, "generation", cfg.CanGenerate())
	select {
	case err = <-done:
		cancel()
	case <-root.Done():
		ctx, stop := context.WithTimeout(context.Background(), 16*time.Second)
		defer stop()
		err = srv.Shutdown(ctx)
	}
	app.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
func main() {
	if err := run(); err != nil {
		slog.Error("startup or shutdown failed", "cause", err)
		os.Exit(1)
	}
}
