package toolrag

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// ErrDisabled indica que a projeção está desligada; o chamador usa o catálogo cheio.
var ErrDisabled = errors.New("toolrag: desligado")

// Projection é o resultado auditável de uma seleção. Core, TopK e MaxChars
// formam o contrato determinístico consumido pelo teste do worker.
type Projection struct {
	Query    string         `json:"query"`
	Chosen   []string       `json:"chosen"`
	Dropped  []string       `json:"dropped"`
	Sizes    map[string]int `json:"sizes"`
	Chars    int            `json:"chars"`
	Fallback string         `json:"fallback,omitempty"`
	Elapsed  string         `json:"elapsed"`
	Core     []string       `json:"core"`
	TopK     int            `json:"topk"`
	MaxChars int            `json:"max_chars"`
	Tools    []Tool         `json:"-"`
}

// Projector seleciona ferramentas para uma consulta.
type Projector struct {
	cfg   Config
	emb   Embedder
	cat   Catalog
	idx   *Index
	now   func() time.Time
	audit *os.File
}

// NewProjector indexa o catálogo. Com cfg desligada, devolve ErrDisabled no Project.
// Falha ao indexar (embedding indisponível) não é erro: Project cai no fallback lexical.
func NewProjector(ctx context.Context, cfg Config, emb Embedder, tools []Tool) (*Projector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cat := NewCatalog(tools)
	p := &Projector{cfg: cfg, emb: emb, cat: cat, now: time.Now}
	if emb != nil && cfg.Enabled {
		if idx, err := Build(ctx, cfg, emb, cat); err == nil {
			p.idx = idx
		}
	}
	return p, nil
}

// Project escolhe ferramentas para a consulta, sempre incluindo as core.
// As core contam contra TopK; se já encherem TopK, nenhuma ranqueada entra.
// Qualquer falha de embedding cai no ranking lexical; a projeção nunca
// devolve erro exceto ErrDisabled.
func (p *Projector) Project(ctx context.Context, query string) (Projection, error) {
	if !p.cfg.Enabled {
		return Projection{}, ErrDisabled
	}
	started := p.now()

	core := make([]string, 0)
	for _, t := range p.cat.Tools {
		if t.Core {
			core = append(core, t.Name)
		}
	}

	ranked, fallback := p.rank(ctx, query)

	chosen := make([]Tool, 0, p.cfg.TopK)
	seen := map[string]bool{}
	chars := 0
	add := func(t Tool, force bool) {
		if seen[t.Name] || len(chosen) >= p.cfg.TopK {
			return
		}
		size := len(t.Text())
		if !force && chars+size > p.cfg.MaxChars {
			return
		}
		seen[t.Name] = true
		chosen = append(chosen, t)
		chars += size
	}
	for _, t := range p.cat.Tools {
		if t.Core {
			add(t, true)
		}
	}
	for _, pos := range ranked {
		if t, ok := p.toolAt(pos); ok && !t.Core {
			add(t, false)
		}
	}

	proj := Projection{
		Query: query, Chars: chars, Fallback: fallback,
		Elapsed: p.now().Sub(started).String(), Tools: chosen,
		Core: core, TopK: p.cfg.TopK, MaxChars: p.cfg.MaxChars,
		Chosen: []string{}, Dropped: []string{},
		Sizes: make(map[string]int, len(chosen)),
	}
	for _, t := range chosen {
		proj.Chosen = append(proj.Chosen, t.Name)
	}
	for _, t := range p.cat.Tools {
		if !seen[t.Name] {
			proj.Dropped = append(proj.Dropped, t.Name)
			seen[t.Name] = true // nomes duplicados no catálogo só aparecem uma vez
		}
	}
	for _, t := range chosen {
		proj.Sizes[t.Name] = len(t.Text())
	}
	p.writeAudit(proj)
	return proj, nil
}

// rank devolve as posições ordenadas por relevância e o motivo do fallback.
func (p *Projector) rank(ctx context.Context, query string) ([]int, string) {
	lex := func() []int {
		if p.idx != nil {
			return p.idx.keywordRank(query)
		}
		return (&Index{catalog: p.cat}).keywordRank(query)
	}
	if p.emb == nil || p.idx == nil {
		return lex(), "no_embedding"
	}
	cctx, cancel := context.WithTimeout(ctx, p.cfg.Timeout)
	defer cancel()
	vecs, err := p.emb.Embed(cctx, []string{query})
	if err != nil || len(vecs) == 0 || len(vecs[0]) == 0 {
		return lex(), "embedding_error"
	}
	order := p.idx.TopK(vecs[0], len(p.cat.Tools))
	if len(order) == 0 {
		return lex(), "embedding_error"
	}
	return order, ""
}

func (p *Projector) toolAt(pos int) (Tool, bool) {
	if pos < 0 || pos >= len(p.cat.Tools) {
		return Tool{}, false
	}
	return p.cat.Tools[pos], true
}

func (p *Projector) writeAudit(proj Projection) {
	if p.cfg.AuditPath == "" {
		return
	}
	if p.audit == nil {
		if dir := filepath.Dir(p.cfg.AuditPath); dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return
			}
		}
		f, err := os.OpenFile(p.cfg.AuditPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		p.audit = f
	}
	raw, err := proj.Manifest()
	if err != nil {
		return
	}
	_, _ = p.audit.Write(append(raw, '\n'))
}

// Close fecha o arquivo de auditoria.
func (p *Projector) Close() error {
	if p.audit == nil {
		return nil
	}
	err := p.audit.Close()
	p.audit = nil
	return err
}
