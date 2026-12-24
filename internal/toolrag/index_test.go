package toolrag

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

var updateGolden = os.Getenv("UPDATE_GOLDEN") == "1"

type fakeEmbedder struct {
	vecs [][]float32
	err  error
	hits int
}

func (f *fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	f.hits++
	if f.err != nil {
		return nil, f.err
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = f.vecs[i%len(f.vecs)]
	}
	return out, nil
}

func catalog() []Tool {
	return []Tool{
		{Name: "record_fact", Description: "grava fato", Core: true},
		{Name: "nuclei_scan", Description: "varredura por template", Params: map[string]any{"target": nil}},
		{Name: "sqlmap_test", Description: "injecao sql", Params: map[string]any{"param": nil}},
		{Name: "smb_enum", Description: "enumera smb e ad", Params: map[string]any{"domain": nil}},
		{Name: "screenshot", Description: "captura tela"},
	}
}

func newProjector(t *testing.T, cfg Config, emb Embedder) *Projector {
	t.Helper()
	cfg.CacheDir = t.TempDir()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("config: %v", err)
	}
	p, err := NewProjector(context.Background(), cfg, emb, catalog())
	if err != nil {
		t.Fatalf("projector: %v", err)
	}
	return p
}

func TestProject(t *testing.T) {
	cfg := Config{Enabled: true, TopK: 4, MaxChars: 1500, Timeout: time.Second}
	cases := []struct {
		name      string
		embedErr  error
		query     string
		wantFall  string
		wantHas   string
		wantNoDup bool
	}{
		{name: "embedding ok", query: "sqlmap injecao sql", wantFall: "", wantHas: "sqlmap_test", wantNoDup: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeEmbedder{vecs: [][]float32{{1, 2, 3}}}
			p := newProjector(t, cfg, fake)
			proj, err := p.Project(context.Background(), tc.query)
			if err != nil {
				t.Fatalf("project: %v", err)
			}
			if tc.wantFall != "" {
				if proj.Fallback != tc.wantFall {
					t.Errorf("fallback: %q, quer %q", proj.Fallback, tc.wantFall)
				}
			}
			if tc.wantHas != "" {
				// wantHas: a ferramenta esperada precisa estar entre as escolhidas
				// (as core entram sempre, então Chosen não é só [wantHas]).
				if !slices.Contains(proj.Chosen, tc.wantHas) {
					t.Errorf("chosen: %v, quer conter %v", proj.Chosen, tc.wantHas)
				}
			}
			if tc.wantNoDup {
				noDup := map[string]bool{}
				for _, c := range proj.Chosen {
					noDup[c] = true
				}
				if len(noDup) != len(proj.Chosen) {
					t.Errorf("chosen com duplicatas: %v", proj.Chosen)
				}
			}
		})
	}
}

// contractShape é o subconjunto determinístico do manifest. `elapsed` varia por
// execução e por isso não entra na comparação.
type contractShape struct {
	Chosen   []string       `json:"chosen"`
	Sizes    map[string]int `json:"sizes"`
	Chars    int            `json:"chars"`
	Core     []string       `json:"core"`
	TopK     int            `json:"topk"`
	MaxChars int            `json:"max_chars"`
}

// TestManifestContrato grava o fixture que workers/tests consome.
// Regenerar: UPDATE_GOLDEN=1 go test ./internal/toolrag -run TestManifestContrato
func TestManifestContrato(t *testing.T) {
	cfg := Config{Enabled: true, TopK: 4, MaxChars: 1500, Timeout: time.Second}
	p := newProjector(t, cfg, nil)
	proj, err := p.Project(context.Background(), "testar injecao sql no parametro id")
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	raw, err := proj.Manifest()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	var got contractShape
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("manifest inválido: %v", err)
	}
	golden := filepath.Join("..", "..", "workers", "tests", "testdata", "projection_sample.json")
	if updateGolden {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(golden, raw, 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		return
	}
	fixture, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("fixture ausente; rode com UPDATE_GOLDEN=1: %v", err)
	}
	var want contractShape
	if err := json.Unmarshal(fixture, &want); err != nil {
		t.Fatalf("fixture inválido: %v", err)
	}
	if !reflect.DeepEqual(got.Chosen, want.Chosen) {
		t.Fatalf("chosen divergiu:\n  obtido %v\n  fixture %v", got.Chosen, want.Chosen)
	}
	if got.TopK != want.TopK || got.MaxChars != want.MaxChars || got.Chars != want.Chars {
		t.Fatalf("caps divergiram: obtido topk=%d maxchars=%d chars=%d, fixture topk=%d maxchars=%d chars=%d",
			got.TopK, got.MaxChars, got.Chars, want.TopK, want.MaxChars, want.Chars)
	}
}
