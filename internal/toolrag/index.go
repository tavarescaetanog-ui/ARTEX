package toolrag

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Tool é uma ferramenta projetável. Params pode ser o schema JSON completo
// (com "type":"object") ou apenas o mapa de propriedades; ToOpenAITools
// normaliza os dois casos.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Params      map[string]any `json:"params,omitempty"`
	Core        bool           `json:"core,omitempty"`
}

// Text devolve o texto indexado da ferramenta (nome + descrição + parâmetros).
func (t Tool) Text() string {
	keys := make([]string, 0, len(t.Params))
	for k := range t.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return t.Name + " " + t.Description + " " + strings.Join(keys, " ")
}

// Embedder produz vetores para uma lista de textos.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// HTTPDoer abstrai o cliente HTTP para teste.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// Catalog é o conjunto imutável de ferramentas de um agente.
type Catalog struct {
	Tools []Tool `json:"tools"`
	Hash  string `json:"hash"`
}

// NewCatalog calcula o hash do catálogo. O hash cobre nome, descrição, flag core
// e os parâmetros completos (não só nomes), para que qualquer mudança textual
// force re-embedding; o prefixo de versão invalida caches antigos.
func NewCatalog(tools []Tool) Catalog {
	sb := strings.Builder{}
	sb.WriteString("v1\x00")
	for _, t := range tools {
		params, err := json.Marshal(t.Params) // encoding/json ordena as chaves de mapas
		if err != nil {
			params = []byte(fmt.Sprint(t.Params))
		}
		sb.WriteString(t.Name)
		sb.WriteByte(0)
		sb.WriteString(t.Description)
		sb.WriteByte(0)
		if t.Core {
			sb.WriteByte('1')
		} else {
			sb.WriteByte('0')
		}
		sb.WriteByte(0)
		sb.Write(params)
		sb.WriteByte(0)
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return Catalog{Tools: tools, Hash: hex.EncodeToString(sum[:8])}
}

// Index guarda vetores normalizados alinhados a Catalog.Tools.
type Index struct {
	catalog Catalog
	vectors [][]float32
	dim     int
	mu      sync.RWMutex
}

// Build carrega o índice do cache em disco ou embeda e grava o cache.
func Build(ctx context.Context, cfg Config, emb Embedder, cat Catalog) (*Index, error) {
	path := cachePath(cfg.CacheDir, cat.Hash)
	if raw, err := os.ReadFile(path); err == nil {
		if idx, lerr := loadIndex(raw); lerr == nil && idx.catalog.Hash == cat.Hash &&
			len(idx.catalog.Tools) == len(cat.Tools) {
			return idx, nil
		}
		// cache corrompido: re-embeda e sobrescreve abaixo.
	}
	if len(cat.Tools) == 0 {
		return nil, fmt.Errorf("toolrag: catálogo vazio")
	}
	texts := make([]string, len(cat.Tools))
	for i, t := range cat.Tools {
		texts[i] = t.Text()
	}
	cctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	vecs, err := emb.Embed(cctx, texts)
	if err != nil {
		return nil, fmt.Errorf("toolrag: embed: %w", err)
	}
	if len(vecs) != len(cat.Tools) {
		return nil, fmt.Errorf("toolrag: %d vetores para %d ferramentas", len(vecs), len(cat.Tools))
	}
	if len(vecs[0]) == 0 {
		return nil, fmt.Errorf("toolrag: vetores vazios")
	}
	idx := &Index{catalog: cat, vectors: normalizeAll(vecs), dim: len(vecs[0])}
	if raw, err := idx.marshal(); err == nil {
		if err := os.MkdirAll(cfg.CacheDir, 0o755); err == nil {
			_ = os.WriteFile(path, raw, 0o644)
		}
	}
	return idx, nil
}

// Tool devolve a ferramenta na posição pos.
func (i *Index) Tool(pos int) (Tool, bool) {
	if pos < 0 || pos >= len(i.catalog.Tools) {
		return Tool{}, false
	}
	return i.catalog.Tools[pos], true
}

// TopK ordena as posições por cosseno com a consulta e devolve as k maiores.
func (i *Index) TopK(queryVec []float32, k int) []int {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if len(i.vectors) == 0 {
		return nil
	}
	q := normalize(queryVec)
	type sc struct {
		pos int
		v   float64
	}
	scores := make([]sc, 0, len(i.vectors))
	for pos, v := range i.vectors {
		if len(v) != len(q) {
			continue
		}
		scores = append(scores, sc{pos: pos, v: cosine(q, v)})
	}
	sort.SliceStable(scores, func(a, b int) bool { return scores[a].v > scores[b].v })
	if k > len(scores) {
		k = len(scores)
	}
	if k < 0 {
		k = 0
	}
	out := make([]int, 0, k)
	for j := 0; j < k; j++ {
		out = append(out, scores[j].pos)
	}
	return out
}

// keywordRank é o fallback determinístico: pontos por substring em
// nome/descrição/parâmetros, sem rede. Ordem estável por posição no catálogo
// em caso de empate.
func (i *Index) keywordRank(query string) []int {
	i.mu.RLock()
	defer i.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	type sc struct {
		pos int
		n   int
	}
	var scores []sc
	for pos, t := range i.catalog.Tools {
		n := 0
		name := strings.ToLower(t.Name)
		desc := strings.ToLower(t.Description)
		for _, w := range splitWords(q) {
			if w == "" {
				continue
			}
			if strings.Contains(name, w) {
				n += 3
			}
			if strings.Contains(desc, w) {
				n += 2
			}
			for k := range t.Params {
				if strings.Contains(strings.ToLower(k), w) {
					n++
				}
			}
		}
		if n > 0 {
			scores = append(scores, sc{pos: pos, n: n})
		}
	}
	sort.SliceStable(scores, func(a, b int) bool { return scores[a].n > scores[b].n })
	out := make([]int, 0, len(scores))
	for _, s := range scores {
		out = append(out, s.pos)
	}
	return out
}

// splitWords separa a consulta em termos alfanuméricos ('_' preservado).
func splitWords(q string) []string {
	return strings.FieldsFunc(q, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	})
}

// cosine é o produto escalar; com vetores normalizados em L2 equivale ao cosseno.
func cosine(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

// Marshal serializa o índice para o cache em disco.
func (i *Index) Marshal() ([]byte, error) { return i.marshal() }

func (i *Index) marshal() ([]byte, error) {
	return marshalIndex(i.catalog, i.vectors)
}

// loadIndex deserializa um índice do cache.
func loadIndex(raw []byte) (*Index, error) {
	return unmarshalIndex(raw)
}

func cachePath(dir, hash string) string {
	return filepath.Join(dir, "index-"+hash+".bin")
}

func normalize(v []float32) []float32 {
	out := make([]float32, len(v))
	norm := 0.0
	for i, x := range v {
		norm += float64(x) * float64(x)
		out[i] = x
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return out
	}
	for i := range out {
		out[i] = float32(float64(out[i]) / norm)
	}
	return out
}

func normalizeAll(vs [][]float32) [][]float32 {
	out := make([][]float32, len(vs))
	for i, v := range vs {
		out[i] = normalize(v)
	}
	return out
}

// --- serialização binária (versão, catálogo, dim, vetores f32) ---

const (
	indexMagic   = 0x41525458 // "ARTX"
	indexVersion = 2          // v2: grava também Params (v1 perdia os parâmetros)
)

func appendU32(b []byte, v uint32) []byte {
	return binary.LittleEndian.AppendUint32(b, v)
}

func appendStr(b []byte, s string) []byte {
	b = appendU32(b, uint32(len(s)))
	return append(b, s...)
}

func marshalIndex(cat Catalog, vectors [][]float32) ([]byte, error) {
	if len(vectors) == 0 || len(vectors) != len(cat.Tools) {
		return nil, fmt.Errorf("toolrag: índice inconsistente")
	}
	var b []byte
	b = appendU32(b, indexMagic)
	b = appendU32(b, indexVersion)
	b = appendStr(b, cat.Hash)
	b = appendU32(b, uint32(len(cat.Tools)))
	b = appendU32(b, uint32(len(vectors[0])))
	for _, t := range cat.Tools {
		b = appendStr(b, t.Name)
		b = appendStr(b, t.Description)
		if t.Core {
			b = append(b, 1)
		} else {
			b = append(b, 0)
		}
		params := ""
		if t.Params != nil {
			raw, err := json.Marshal(t.Params)
			if err != nil {
				return nil, fmt.Errorf("toolrag: params de %s: %w", t.Name, err)
			}
			params = string(raw)
		}
		b = appendStr(b, params)
	}
	for _, v := range vectors {
		if len(v) != len(vectors[0]) {
			return nil, fmt.Errorf("toolrag: dimensões inconsistentes")
		}
		for _, f := range v {
			b = appendU32(b, math.Float32bits(f))
		}
	}
	return b, nil
}

// reader lê o formato binário e memoriza o primeiro erro (truncamento).
type reader struct {
	b   []byte
	off int
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || r.off+n > len(r.b) {
		r.err = fmt.Errorf("toolrag: cache truncado")
		return nil
	}
	out := r.b[r.off : r.off+n]
	r.off += n
	return out
}

func (r *reader) u32() uint32 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (r *reader) str() string {
	n := int(r.u32())
	b := r.take(n)
	return string(b)
}

func (r *reader) byte1() byte {
	b := r.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}

func unmarshalIndex(raw []byte) (*Index, error) {
	r := &reader{b: raw}
	magic := r.u32()
	if magic != indexMagic {
		return nil, fmt.Errorf("toolrag: magic inválido")
	}
	ver := r.u32()
	if ver != indexVersion {
		return nil, fmt.Errorf("toolrag: versão %d não suportada", ver)
	}
	hash := r.str()
	n := int(r.u32())
	dim := int(r.u32())
	if n == 0 || dim == 0 {
		return nil, fmt.Errorf("toolrag: índice vazio")
	}
	if n > len(raw) || dim > len(raw) {
		return nil, fmt.Errorf("toolrag: cache corrompido")
	}
	tools := make([]Tool, 0, n)
	for i := 0; i < n; i++ {
		t := Tool{Name: r.str(), Description: r.str(), Core: r.byte1() == 1}
		if params := r.str(); params != "" {
			if err := json.Unmarshal([]byte(params), &t.Params); err != nil {
				return nil, fmt.Errorf("toolrag: params no cache: %w", err)
			}
		}
		tools = append(tools, t)
	}
	vectors := make([][]float32, n)
	for i := 0; i < n; i++ {
		v := make([]float32, dim)
		for j := 0; j < dim; j++ {
			v[j] = math.Float32frombits(r.u32())
		}
		vectors[i] = v
	}
	if r.err != nil {
		return nil, r.err
	}
	return &Index{catalog: Catalog{Tools: tools, Hash: hash}, vectors: vectors, dim: dim}, nil
}
