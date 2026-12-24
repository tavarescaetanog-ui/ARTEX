package toolrag

import "encoding/json"

// emptySchema é o schema mínimo válido quando a ferramenta não declara parâmetros.
func emptySchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

// normalizeParams aceita o schema completo ou só o mapa de propriedades.
func normalizeParams(p map[string]any) map[string]any {
	if len(p) == 0 {
		return emptySchema()
	}
	if t, ok := p["type"].(string); ok && t == "object" {
		return p
	}
	return map[string]any{"type": "object", "properties": p}
}

// OpenAITool é a ferramenta no formato OpenAI (functions).
type OpenAITool struct {
	Type     string     `json:"type"`
	Function OpenAIFunc `json:"function"`
}

// OpenAIFunc é o payload da função.
type OpenAIFunc struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ToOpenAITools converte a projeção para o formato de tools do request.
func ToOpenAITools(tools []Tool) []OpenAITool {
	out := make([]OpenAITool, 0, len(tools))
	for _, t := range tools {
		out = append(out, OpenAITool{
			Type: "function",
			Function: OpenAIFunc{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  normalizeParams(t.Params),
			},
		})
	}
	return out
}

// Manifest devolve a projeção serializável para log, auditoria e o contrato
// consumido pelo teste do worker. Registra quais ferramentas entraram, não o
// schema delas (para o schema, consulte o catálogo do agente).
func (p Projection) Manifest() ([]byte, error) {
	return json.Marshal(map[string]any{
		"query":     p.Query,
		"chosen":    p.Chosen,
		"dropped":   p.Dropped,
		"sizes":     p.Sizes,
		"chars":     p.Chars,
		"fallback":  p.Fallback,
		"elapsed":   p.Elapsed,
		"core":      p.Core,
		"topk":      p.TopK,
		"max_chars": p.MaxChars,
	})
}
