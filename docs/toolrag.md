# Tool RAG

Projeta no contexto apenas as ferramentas relevantes para o intent corrente. **Desligada por
padrão**: sem `ARTEX_TOOL_RAG=1` o agente recebe o catálogo completo e nada muda.

## Pipeline

1. O catálogo do agente (nome + descrição + nomes de parâmetro) é indexado uma vez.
2. Cada ferramenta vira um vetor via `POST /embeddings` do mesmo endpoint OpenAI-compatível
   do LLM, normalizado em L2.
3. A consulta (intent) é embedada e ordenada por cosseno.
4. Só o top-k entra no contexto, no formato `tools` de funções OpenAI.

O índice é cacheado em disco por hash do catálogo (`ARTEX_TOOL_RAG_CACHE_DIR`). Catálogo
inalterado não reembeda. O hash cobre nome, descrição, flag `Core` e parâmetros completos,
então mudar a descrição ou o schema de uma ferramenta invalida o cache.

## Variáveis

| Variável | Padrão | Faixa |
|---|---|---|
| `ARTEX_TOOL_RAG` | desligada | `1` liga |
| `ARTEX_TOOL_RAG_TOPK` | 8 | 4–32 |
| `ARTEX_TOOL_RAG_MAX_CHARS` | 6000 | 1500–40000 |
| `ARTEX_TOOL_RAG_TIMEOUT_MS` | 2500 | 200–30000 |
| `ARTEX_TOOL_RAG_CACHE_DIR` | `$TMPDIR/artex-toolrag` | caminho |
| `ARTEX_TOOL_RAG_AUDIT` | vazio (sem log) | caminho `.jsonl` |
| `ARTEX_EMBED_BASE_URL` / `ARTEX_EMBED_MODEL` | — / `text-embedding` | endpoint |

## Fallback

Embedding falhou, estourou timeout ou não há embedder: a ordenação cai para busca lexical
determinística em nome, descrição e parâmetros. `Projection.Fallback` registra
`embedding_error` ou `no_embedding`. **A projeção nunca derruba o loop.**

## Garantias

- Ferramentas marcadas `Core` entram sempre, antes do ranking. Elas contam contra `TopK`.
- Cap de caracteres e de top-k são aplicados no ponto de inserção, nunca depois.
- Deduplicação por nome.
- Toda seleção vai para o JSONL de auditoria com consulta, escolhidas, descartadas e tempo.

## Contrato Go↔Python

- `Projection.Manifest()` é o contrato entre Go e o teste Python. O fixture
  `workers/tests/testdata/projection_sample.json` é **gerado** por
  `UPDATE_GOLDEN=1 go test ./internal/toolrag -run TestManifestContrato`, não escrito à mão.
- `Tool.Params` aceita o schema completo ou só o mapa de propriedades; a normalização
  acontece em `ToOpenAITools`.
- O manifest registra **quais** ferramentas entraram, não **como** o schema delas é. Para o
  schema, consulte o catálogo do agente.

## Limitações

- Busca lexical não entende sinônimo fora do vocabulário da descrição: descrição vaga
  esconde ferramenta. Audite `Dropped` nas primeiras semanas.
- Um único vetor por ferramenta; catálogo grande com descrições parecidas ordena por margem
  pequena.
- Sem `ARTEX_EMBED_BASE_URL` configurado, opera sempre em modo lexical.
- O cap de caracteres conta caracteres, não tokens: é proxy conservador, não exato.
