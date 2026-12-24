package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
)

func TestProbeLocalModelServerReadsLlamaProps(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/props":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_slots": 2,
				"default_generation_settings": map[string]any{
					"n_ctx": 131072,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := agent.Config{Format: "openai", BaseURL: srv.URL + "/v1"}
	got := probeLocalModelServer(cfg)
	if got.WindowTokens != 131072 {
		t.Fatalf("WindowTokens = %d, want 131072", got.WindowTokens)
	}
	if got.Slots != 2 {
		t.Fatalf("Slots = %d, want 2", got.Slots)
	}
}

func TestLocalModelStatusWarnsWhenProofPrereqsAreOff(t *testing.T) {
	s := &Server{}
	s.llmCfg = agent.Config{Format: "openai", BaseURL: "http://127.0.0.1:1/v1", ContextWindowK: 0}
	s.llmOn = true
	status := s.localModelStatus()
	if !status.Local {
		t.Fatal("loopback profile must be treated as local")
	}
	codes := map[string]bool{}
	for _, w := range status.Warnings {
		codes[w.Code] = true
		if strings.TrimSpace(w.Message) == "" {
			t.Fatalf("warning %s has an empty message", w.Code)
		}
	}
	if !codes["context_window_unset"] {
		t.Fatalf("warnings = %#v, want context_window_unset", status.Warnings)
	}
}

func TestCompactionWindowForLocalUnsetUsesConservativeWindow(t *testing.T) {
	s := &Server{}
	cfg := agent.Config{Format: "openai", BaseURL: "http://127.0.0.1:1/v1", ContextWindowK: 0}
	if got := s.compactionWindowFor(cfg); got != agent.ConservativeLocalWindowTokens {
		t.Fatalf("compactionWindowFor local unset = %d, want %d", got, agent.ConservativeLocalWindowTokens)
	}
	hosted := agent.Config{Format: "openai", BaseURL: "https://api.openai.com/v1", ContextWindowK: 0}
	if got := s.compactionWindowFor(hosted); got != hosted.CompactionWindow() {
		t.Fatalf("hosted unset window = %d, want default %d", got, hosted.CompactionWindow())
	}
}

func TestIsRetryableStreamErrorRejectsLocalOverflow(t *testing.T) {
	if isRetryableStreamError(errString("the request exceeds the available context size")) {
		t.Fatal("local overflow must not be retried as a transient stream error")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
