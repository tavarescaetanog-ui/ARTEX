package toolrag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

// OpenAIEmbedder usa o POST /embeddings do endpoint compatível com OpenAI.
type OpenAIEmbedder struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  HTTPDoer
}

// Embed chama POST /embeddings no formato OpenAI.
func (e *OpenAIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if e.BaseURL == "" {
		return nil, fmt.Errorf("toolrag: base url de embedding vazia")
	}
	body, err := json.Marshal(map[string]any{"model": e.Model, "input": texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		trimSlash(e.BaseURL)+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if e.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+e.APIKey)
	}
	client := e.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("toolrag: embeddings %d: %s", resp.StatusCode, string(raw[:minInt(len(raw), 200)]))
	}
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	vecs := make([][]float32, len(out.Data))
	for i, d := range out.Data {
		vecs[i] = d.Embedding
	}
	return vecs, nil
}

// NewEmbedderFromEnv reaproveita a config de LLM existente.
func NewEmbedderFromEnv() *OpenAIEmbedder {
	return &OpenAIEmbedder{
		BaseURL: os.Getenv("ARTEX_EMBED_BASE_URL"),
		APIKey:  os.Getenv("ARTEX_EMBED_API_KEY"),
		Model:   envOr("ARTEX_EMBED_MODEL", "text-embedding"),
	}
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// minInt evita colisão com o builtin min (Go 1.21+) em contextos ambíguos.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
