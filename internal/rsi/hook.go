package rsi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// SlowPathMS é o limite acima do qual um passo conta como caminho lento.
const SlowPathMS = 300_000

// RunStep é um passo do transcrito do run, no formato que o extrator Python também lê.
type RunStep struct {
	Index    int    `json:"index"`
	Tool     string `json:"tool"`
	Skill    string `json:"skill_slug"`
	Status   string `json:"status"`
	Duration int    `json:"duration_ms"`
	Error    string `json:"error"`
	Operator bool   `json:"operator_intervention"`
	Output   string `json:"output"`
}

// RecordFromRun é o hook chamado no fim do run (Fase 1 chama daqui).
// Grava apenas lacunas com sinal objetivo; tudo entra como pending.
func RecordFromRun(ctx context.Context, s *Store, runID string, steps []RunStep) (int, error) {
	if runID == "" {
		return 0, fmt.Errorf("rsi: run id vazio")
	}
	inserted := 0
	for _, l := range Extract(steps, runID) {
		if _, err := s.Insert(ctx, l); err != nil {
			return inserted, err
		}
		inserted++
	}
	return inserted, nil
}

// Extract aplica as regras objetivas de extração. Determinístico.
// Espelha workers/rsi/extract_gaps.py.
func Extract(steps []RunStep, runID string) []Lesson {
	var out []Lesson
	seen := map[string]bool{}
	for _, st := range steps {
		if st.Skill == "" {
			continue
		}
		var l Lesson
		switch {
		case st.Status == "tool_missing":
			l = Lesson{
				SkillSlug: st.Skill, GapType: GapMissingTool,
				Trigger:    fmt.Sprintf("%s ausente no worker", st.Tool),
				WhatFailed: "ferramenta nao esta no PATH", Confidence: 0.9,
			}
		case st.Status == "failed" && st.Error != "":
			l = Lesson{
				SkillSlug: st.Skill, GapType: GapSkillFailure,
				Trigger:    fmt.Sprintf("%s falhou: %s", st.Tool, st.Error),
				WhatFailed: st.Error, Confidence: 0.6,
			}
		case st.Operator:
			l = Lesson{
				SkillSlug: st.Skill, GapType: GapManualIntervention,
				Trigger:    fmt.Sprintf("operador precisou intervir em %s", st.Tool),
				WhatWorked: "intervencao manual resolveu", Confidence: 0.5,
			}
		case st.Duration > SlowPathMS:
			l = Lesson{
				SkillSlug: st.Skill, GapType: GapSlowPath,
				Trigger:    fmt.Sprintf("%s levou %ds", st.Tool, st.Duration/1000),
				Confidence: 0.4,
			}
		default:
			continue
		}
		key := l.SkillSlug + "\x00" + l.GapType + "\x00" + l.Trigger
		if seen[key] {
			continue
		}
		seen[key] = true
		l.SourceRunID = runID
		l.Status = StatusPending
		out = append(out, l)
	}
	return out
}

// ReadTranscript lê um transcrito JSON: uma lista de passos ou {"steps": [...]}.
func ReadTranscript(r io.Reader) ([]RunStep, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var steps []RunStep
	if err := json.Unmarshal(raw, &steps); err == nil {
		return steps, nil
	}
	var wrapped struct {
		Steps []RunStep `json:"steps"`
	}
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, fmt.Errorf("rsi: transcrito inválido: %w", err)
	}
	return wrapped.Steps, nil
}
