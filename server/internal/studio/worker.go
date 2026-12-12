package studio

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
)

type workContext struct {
	Prompt         string   `json:"prompt"`
	CurrentSummary string   `json:"currentSummary,omitempty"`
	CurrentHTML    string   `json:"currentHtml,omitempty"`
	Clarifications []string `json:"clarifications,omitempty"`
}
type artifact struct {
	Summary string `json:"summary"`
	HTML    string `json:"html"`
}
type usage struct {
	Input, Output int
	Known         bool
}
type generator interface {
	Plan(context.Context, workContext) (Brief, usage, error)
	Build(context.Context, workContext, Brief) (artifact, usage, error)
}

func (s *Store) workInput(ctx context.Context, r Run) (in workContext, err error) {
	in.Prompt = r.Prompt
	if r.BaseVersion > 0 {
		// A restore has a short history label. Planning needs the description of
		// the generated source, including when the user restored a restore.
		err = s.db.QueryRow(ctx, `SELECT COALESCE((
			SELECT source.summary FROM versions source WHERE source.project_id = v.project_id
			AND source.content_hash = v.content_hash AND source.restored_from IS NULL
			AND source.number <= v.number ORDER BY source.number DESC LIMIT 1
		), v.summary), v.html FROM versions v WHERE v.project_id=$1 AND v.number=$2`,
			r.ProjectID, r.BaseVersion).Scan(&in.CurrentSummary, &in.CurrentHTML)
		if err != nil {
			return
		}
	}
	rows, err := s.db.Query(ctx, `SELECT status,prompt,coalesce(brief->>'message','') FROM runs
 WHERE project_id=$1 AND id<>$2 AND coalesce(base_version,0)=$3
 ORDER BY created_at DESC,id DESC LIMIT 3`, r.ProjectID, r.ID, r.BaseVersion)
	if err != nil {
		return in, err
	}
	defer rows.Close()
	for rows.Next() {
		var status, prompt, question string
		if err = rows.Scan(&status, &prompt, &question); err != nil {
			return in, err
		}
		if status != "needs_input" {
			break
		}
		in.Clarifications = append([]string{prompt, question}, in.Clarifications...)
	}
	return in, rows.Err()
}

func (r *Run) account(u usage) {
	if !u.Known {
		return
	}
	if r.InputTokens == nil {
		r.InputTokens = new(int)
		r.OutputTokens = new(int)
	}
	*r.InputTokens += u.Input
	*r.OutputTokens += u.Output
}

func (s *Store) stage(ctx context.Context, r *Run, status string, calls int) error {
	var brief any
	if r.Brief != nil {
		b, e := json.Marshal(r.Brief)
		if e != nil {
			return e
		}
		brief = string(b)
	}
	tag, err := s.db.Exec(ctx, `UPDATE runs SET status=$2,model_calls=$3,brief=$4::jsonb,
 input_tokens=$5,output_tokens=$6,updated_at=statement_timestamp(),
 finished_at=CASE WHEN $2::text IN ('needs_input','unsupported') THEN statement_timestamp() ELSE NULL END
 WHERE id=$1 AND finished_at IS NULL AND created_at>statement_timestamp()-interval '120 seconds'`,
		r.ID, status, calls, brief, r.InputTokens, r.OutputTokens)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errStale
	}
	r.Status = status
	r.ModelCalls = calls
	return nil
}

// Terminal errors keep old snapshots intact. A short independent context lets
// a cancelled generation record its terminal state before the service exits.
func (s *Store) finishError(r Run, code string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status := "failed"
	if code == "RUN_EXPIRED" {
		status = "interrupted"
	}
	_, err := s.db.Exec(ctx, `UPDATE runs SET status=$2,error_code=$3,input_tokens=$4,output_tokens=$5,
 updated_at=statement_timestamp(),finished_at=statement_timestamp() WHERE id=$1 AND finished_at IS NULL`, r.ID, status, code, r.InputTokens, r.OutputTokens)
	if err != nil {
		slog.Warn("terminal update unavailable", "run", r.ID)
	}
	slog.Warn("generation stopped", "run", r.ID, "stage", r.Status, "reason", code, "calls", r.ModelCalls)
}
func (s *Store) expire(ctx context.Context) error {
	_, e := s.db.Exec(ctx, `UPDATE runs SET status='interrupted',error_code='RUN_EXPIRED',
 updated_at=statement_timestamp(),finished_at=statement_timestamp()
 WHERE finished_at IS NULL AND created_at<=statement_timestamp()-interval '120 seconds'`)
	return e
}
func (s *Store) Maintenance(ctx context.Context) {
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	for {
		if err := s.expire(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("task expiry check unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func (s *Store) save(ctx context.Context, r Run, visitor string, file artifact) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	n, err := lockHead(ctx, tx, visitor, r.ProjectID)
	if err != nil {
		return err
	}
	if n != r.BaseVersion {
		return errStale
	}
	var canSave bool
	if err = tx.QueryRow(ctx, `SELECT status='checking' AND created_at>clock_timestamp()-interval '120 seconds' FROM runs
 WHERE id=$1 AND project_id=$2 FOR UPDATE`, r.ID, r.ProjectID).Scan(&canSave); err != nil {
		return err
	}
	if !canSave {
		return errStale
	}
	_, err = tx.Exec(ctx, `INSERT INTO versions (project_id,number,request_id,parent_number,summary,html,content_hash)
 VALUES($1,$2,$3,NULLIF($4::int,0),$5,$6,$7)`, r.ProjectID, n+1, r.RequestID, n, file.Summary, file.HTML, digest(file.HTML))
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE projects SET current_version=$2,updated_at=clock_timestamp() WHERE id=$1`, r.ProjectID, n+1); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE runs SET status='saved',result_version=$2,updated_at=statement_timestamp(),finished_at=statement_timestamp()
 WHERE id=$1 AND finished_at IS NULL AND created_at>statement_timestamp()-interval '120 seconds'`, r.ID, n+1)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errStale
	}
	return tx.Commit(ctx)
}
func (s *Store) process(root context.Context, j job, model generator) {
	r := j.run
	ctx, cancel := context.WithDeadline(root, r.CreatedAt.Add(runTTL))
	defer cancel()
	defer func() {
		if recover() != nil {
			s.finishError(r, "INTERNAL")
		}
	}()
	stop := func(err error) {
		code := "INTERNAL"
		var me modelError
		switch {
		case ctx.Err() != nil:
			code = "RUN_EXPIRED"
		case errors.As(err, &me):
			code = string(me)
		case errors.Is(err, errStale):
			code = "STALE_BASE"
		}
		s.finishError(r, code)
	}
	in, err := s.workInput(ctx, r)
	if err != nil {
		stop(err)
		return
	}
	if err = s.stage(ctx, &r, "planning", 1); err != nil {
		stop(err)
		return
	}
	brief, u, err := model.Plan(ctx, in)
	r.account(u)
	if err != nil {
		stop(err)
		return
	}
	if !brief.valid() {
		stop(modelError("MODEL_INVALID"))
		return
	}
	r.Brief = &brief
	if brief.Action != "build" {
		status := "needs_input"
		if brief.Action == "unsupported" {
			status = "unsupported"
		}
		if err = s.stage(ctx, &r, status, 1); err != nil {
			stop(err)
		}
		return
	}
	if err = s.stage(ctx, &r, "generating", 2); err != nil {
		stop(err)
		return
	}
	file, u, err := model.Build(ctx, in, brief)
	r.account(u)
	if err != nil {
		stop(err)
		return
	}
	if err = s.stage(ctx, &r, "checking", 2); err != nil {
		stop(err)
		return
	}
	file.HTML = strings.TrimSpace(file.HTML)
	file.Summary = strings.TrimSpace(file.Summary)
	if !validText(file.Summary, 240) || !validArtifact(file.HTML) || file.HTML == in.CurrentHTML || strings.Contains(file.HTML, s.cfg.Key) && s.cfg.Key != "" {
		stop(modelError("INVALID_ARTIFACT"))
		return
	}
	if err = s.save(ctx, r, j.visitor, file); err != nil {
		if errors.Is(err, errStale) || ctx.Err() != nil {
			stop(err)
		} else {
			s.finishError(r, "SAVE_FAILED")
		}
		return
	}
	slog.Info("generation saved", "run", r.ID, "version", r.BaseVersion+1, "calls", r.ModelCalls, "elapsedMs", time.Since(r.CreatedAt).Milliseconds())
}
