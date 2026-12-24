// Package toolrag projeta no contexto apenas as ferramentas relevantes para o
// intent corrente. Desligada por padrão: sem ARTEX_TOOL_RAG=1 o agente recebe o
// catálogo completo e nada muda.
package toolrag

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	defaultTopK     = 8
	minTopK         = 4
	maxTopK         = 32
	defaultMaxChars = 6000
	minMaxChars     = 1500
	maxMaxChars     = 40000
	defaultTimeout  = 2500 * time.Millisecond
)

// Config controla a projeção de ferramentas.
type Config struct {
	Enabled   bool
	TopK      int
	MaxChars  int
	Timeout   time.Duration
	CacheDir  string
	AuditPath string
}

// LoadConfig lê o ambiente. Sem ARTEX_TOOL_RAG=1 a projeção não roda.
func LoadConfig() Config {
	cfg := Config{
		Enabled:   envBool("ARTEX_TOOL_RAG"),
		TopK:      clampInt(envInt("ARTEX_TOOL_RAG_TOPK", defaultTopK), minTopK, maxTopK),
		MaxChars:  clampInt(envInt("ARTEX_TOOL_RAG_MAX_CHARS", defaultMaxChars), minMaxChars, maxMaxChars),
		Timeout:   time.Duration(clampInt(envInt("ARTEX_TOOL_RAG_TIMEOUT_MS", int(defaultTimeout.Milliseconds())), 200, 30000)) * time.Millisecond,
		CacheDir:  os.Getenv("ARTEX_TOOL_RAG_CACHE_DIR"),
		AuditPath: os.Getenv("ARTEX_TOOL_RAG_AUDIT"),
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = filepath.Join(os.TempDir(), "artex-toolrag")
	}
	return cfg
}

// Validate recusa configuração que degradaria a janela sem aviso.
func (c Config) Validate() error {
	if c.TopK < minTopK || c.TopK > maxTopK {
		return fmt.Errorf("toolrag: topk %d fora de [%d,%d]", c.TopK, minTopK, maxTopK)
	}
	if c.MaxChars < minMaxChars || c.MaxChars > maxMaxChars {
		return fmt.Errorf("toolrag: maxchars %d fora de [%d,%d]", c.MaxChars, minMaxChars, maxMaxChars)
	}
	if c.CacheDir == "" {
		return fmt.Errorf("toolrag: cache dir vazio")
	}
	return nil
}

func envBool(k string) bool {
	switch os.Getenv(k) {
	case "1", "true", "TRUE", "on", "yes":
		return true
	}
	return false
}

func envInt(k string, def int) int {
	raw := os.Getenv(k)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
