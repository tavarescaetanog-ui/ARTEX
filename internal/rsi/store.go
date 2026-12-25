package rsi

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// Status de uma lição.
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

// GapType classifica a lacuna.
const (
	GapMissingTool        = "missing_tool"
	GapSkillFailure       = "skill_failure"
	GapManualIntervention = "manual_intervention"
	GapSlowPath           = "slow_path"
	GapWrongOutput        = "wrong_output"
)

// Lesson é uma lacuna observada num run, ainda não aplicada.
type Lesson struct {
	ID          int64      `json:"id"`
	SkillSlug   string     `json:"skill_slug"`
	GapType     string     `json:"gap_type"`
	Trigger     string     `json:"trigger"`
	WhatWorked  string     `json:"what_worked"`
	WhatFailed  string     `json:"what_failed"`
	Confidence  float64    `json:"confidence"`
	SourceRunID string     `json:"source_run_id"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
	Reviewer    string     `json:"reviewer,omitempty"`
}

// Gap é uma linha agregada de skill_gaps.
type Gap struct {
	SkillSlug      string `json:"skill_slug"`
	GapType        string `json:"gap_type"`
	Occurrences    int    `json:"occurrences"`
	ExampleTrigger string `json:"example_trigger"`
	LastSeen       string `json:"last_seen"`
	Pending        int    `json:"pending"`
	Approved       int    `json:"approved"`
}

// Store embrulha o SQLite.
type Store struct{ db *sql.DB }

// Open abre e migra o banco.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("rsi: migração: %w", err)
	}
	return &Store{db: db}, nil
}

// Close fecha o banco.
func (s *Store) Close() error { return s.db.Close() }

// Insert grava uma lição como pending. Repetição de (skill, gap_type, trigger) é
// ignorada (dedup) e devolve o id da lição existente.
func (s *Store) Insert(ctx context.Context, l Lesson) (int64, error) {
	if l.GapType == "" || l.SkillSlug == "" || l.Trigger == "" || l.SourceRunID == "" {
		return 0, fmt.Errorf("rsi: lição incompleta")
	}
	switch l.GapType {
	case GapMissingTool, GapSkillFailure, GapManualIntervention, GapSlowPath, GapWrongOutput:
	default:
		return 0, fmt.Errorf("rsi: gap_type inválido %q", l.GapType)
	}
	if l.Confidence < 0 || l.Confidence > 1 {
		return 0, fmt.Errorf("rsi: confidence fora de [0,1]")
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO lessons (skill_slug, gap_type, trigger, what_worked, what_failed, confidence, source_run_id, status)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (skill_slug, gap_type, trigger) DO NOTHING`,
		l.SkillSlug, l.GapType, l.Trigger, l.WhatWorked, l.WhatFailed, l.Confidence, l.SourceRunID, StatusPending)
	if err != nil {
		return 0, fmt.Errorf("rsi: insert: %w", err)
	}
	var id int64
	err = s.db.QueryRowContext(ctx,
		`SELECT id FROM lessons WHERE skill_slug = ? AND gap_type = ? AND trigger = ?`,
		l.SkillSlug, l.GapType, l.Trigger).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("rsi: insert: %w", err)
	}
	return id, nil
}

const lessonCols = `id, skill_slug, gap_type, trigger, what_worked, what_failed, confidence, source_run_id, status, created_at, reviewed_at, reviewer`

type scanner interface{ Scan(dest ...any) error }

func scanLesson(sc scanner) (Lesson, error) {
	var l Lesson
	var created string
	var reviewed, reviewer sql.NullString
	if err := sc.Scan(&l.ID, &l.SkillSlug, &l.GapType, &l.Trigger, &l.WhatWorked, &l.WhatFailed,
		&l.Confidence, &l.SourceRunID, &l.Status, &created, &reviewed, &reviewer); err != nil {
		return Lesson{}, err
	}
	l.CreatedAt = parseTS(created)
	if reviewed.Valid {
		if ts := parseTS(reviewed.String); !ts.IsZero() {
			l.ReviewedAt = &ts
		}
	}
	l.Reviewer = reviewer.String
	return l, nil
}

func (s *Store) listLessons(ctx context.Context, q string, args ...any) ([]Lesson, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lesson
	for rows.Next() {
		l, err := scanLesson(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListPending devolve as lições pendentes mais recentes.
func (s *Store) ListPending(ctx context.Context, limit int) ([]Lesson, error) {
	if limit <= 0 {
		limit = 100
	}
	return s.listLessons(ctx, `SELECT `+lessonCols+` FROM lessons WHERE status = ? ORDER BY id DESC LIMIT ?`,
		StatusPending, limit)
}

// ListApproved devolve as lições aprovadas (as únicas injetáveis), mais confiantes primeiro.
func (s *Store) ListApproved(ctx context.Context, limit int) ([]Lesson, error) {
	if limit <= 0 {
		limit = 100
	}
	return s.listLessons(ctx, `SELECT `+lessonCols+` FROM lessons WHERE status = ? ORDER BY confidence DESC, id ASC LIMIT ?`,
		StatusApproved, limit)
}

// Get devolve uma lição pelo id.
func (s *Store) Get(ctx context.Context, id int64) (Lesson, error) {
	l, err := scanLesson(s.db.QueryRowContext(ctx, `SELECT `+lessonCols+` FROM lessons WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Lesson{}, ErrNotFound
	}
	return l, err
}

// SetStatus revisa uma lição pendente. Só pending -> approved/rejected; caso
// contrário devolve ErrNotFound.
func (s *Store) SetStatus(ctx context.Context, id int64, status, reviewer string) error {
	if status != StatusApproved && status != StatusRejected {
		return fmt.Errorf("rsi: status inválido %q", status)
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE lessons SET status = ?, reviewer = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%SZ','now')
WHERE id = ? AND status = ?`, status, reviewer, id, StatusPending)
	if err != nil {
		return fmt.Errorf("rsi: revisar: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListGaps devolve a view skill_gaps (rejected fora).
func (s *Store) ListGaps(ctx context.Context) ([]Gap, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT skill_slug, gap_type, occurrences, example_trigger, last_seen, pending, approved
FROM skill_gaps ORDER BY occurrences DESC, skill_slug, gap_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Gap
	for rows.Next() {
		var g Gap
		if err := rows.Scan(&g.SkillSlug, &g.GapType, &g.Occurrences, &g.ExampleTrigger,
			&g.LastSeen, &g.Pending, &g.Approved); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// parseTS aceita RFC3339 e RFC3339Nano; devolve zero se não casar.
func parseTS(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, s); err == nil {
			return ts
		}
	}
	return time.Time{}
}
