package rsi

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "rsi.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sampleLesson() Lesson {
	return Lesson{
		SkillSlug: "web-content-enum", GapType: GapMissingTool,
		Trigger: "ffuf ausente no worker", Confidence: 0.9, SourceRunID: "run-1",
	}
}

func TestInsertDeduplica(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if _, err := s.Insert(ctx, sampleLesson()); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := s.Insert(ctx, sampleLesson()); err != nil {
		t.Fatalf("insert duplicado: %v", err)
	}
	gaps, err := s.ListGaps(ctx)
	if err != nil {
		t.Fatalf("gaps: %v", err)
	}
	if len(gaps) != 1 || gaps[0].Occurrences != 1 {
		t.Fatalf("dedup falhou: %+v", gaps)
	}
}

func TestInsertValida(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	cases := map[string]Lesson{
		"sem skill":       {GapType: GapMissingTool, Trigger: "x", SourceRunID: "r"},
		"gap invalido":    {SkillSlug: "a", GapType: "nada", Trigger: "x", SourceRunID: "r"},
		"confidence alta": {SkillSlug: "a", GapType: GapSlowPath, Trigger: "x", SourceRunID: "r", Confidence: 2},
	}
	for name, l := range cases {
		if _, err := s.Insert(ctx, l); err == nil {
			t.Fatalf("%s: esperava erro", name)
		}
	}
}

func TestSetStatus(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, err := s.Insert(ctx, sampleLesson())
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := s.SetStatus(ctx, id, StatusApproved, "op"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	// revisar de novo: já não está pending
	if err := s.SetStatus(ctx, id, StatusRejected, "op"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("segunda revisão: %v, quer ErrNotFound", err)
	}
	l, err := s.Get(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if l.Status != StatusApproved || l.Reviewer != "op" || l.ReviewedAt == nil {
		t.Fatalf("revisão não gravada: %+v", l)
	}
	if l.CreatedAt.IsZero() {
		t.Fatalf("created_at não parseado: %+v", l)
	}
	if err := s.SetStatus(ctx, 9999, StatusApproved, "op"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("id inexistente: %v", err)
	}
}

func TestRejectedSaiDaView(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := s.Insert(ctx, sampleLesson())
	if err := s.SetStatus(ctx, id, StatusRejected, "op"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	gaps, err := s.ListGaps(ctx)
	if err != nil {
		t.Fatalf("gaps: %v", err)
	}
	if len(gaps) != 0 {
		t.Fatalf("rejected ainda na view: %+v", gaps)
	}
}

func TestListApprovedSoAprovadas(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := s.Insert(ctx, sampleLesson())
	other := sampleLesson()
	other.Trigger = "nuclei ausente no worker"
	if _, err := s.Insert(ctx, other); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := s.SetStatus(ctx, id, StatusApproved, "op"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	ap, err := s.ListApproved(ctx, 10)
	if err != nil {
		t.Fatalf("approved: %v", err)
	}
	if len(ap) != 1 || ap[0].ID != id {
		t.Fatalf("approved inesperado: %+v", ap)
	}
	pend, _ := s.ListPending(ctx, 10)
	if len(pend) != 1 {
		t.Fatalf("pending inesperado: %+v", pend)
	}
}
