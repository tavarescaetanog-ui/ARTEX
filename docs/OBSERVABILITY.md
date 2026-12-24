# Observabilidade do ARTEX (Fase 5 — fatia neutra)

Stack local e somente leitura para acompanhar chamadas de LLM e de ferramenta,
uso da janela de contexto, tokens, latência e erros, sem exportar conteúdo de
prompt, resposta ou resultado de ferramenta. Inclui três ferramentas offline de
higiene: alerta de janela de contexto, varredura de redação e gate de relatório.

Tudo aqui é aditivo: nenhum arquivo existente do repositório foi alterado.

## Componentes

| Arquivo | O que faz | O que lê |
|---|---|---|
| `docker-compose.observability.yml` | sobe coletor OTel, Tempo, Prometheus, postgres_exporter e Grafana (loopback) | — |
| `observability/otel-collector.yaml` | recebe OTLP, apaga atributos de conteúdo, trunca atributos em 256, grava no Tempo, deriva spanmetrics | traces do ARTEX |
| `observability/tempo.yaml` | armazenamento de traces, retenção 14 dias | — |
| `observability/prometheus.yml` | coleta spanmetrics (:8889) e ledger (:9187), retenção 15 dias | — |
| `observability/postgres-queries.yaml` | queries do postgres_exporter | `llm_usage`, `llm_context`, `llm_profiles` |
| `observability/build_dashboard.py` | gera e valida o JSON do dashboard | métricas acima |
| `scripts/observability/context_alerts.py` | alerta de janela (só token real) + ranking de bytes por ferramenta | JSON de atividade da API |
| `scripts/observability/redaction_check.py` | procura credenciais/canários, sempre mascarado | arquivo de texto |
| `scripts/observability/report_gate.py` | roda `scripts/submission_review/review.py` e a varredura de redação | relatório |

## Subir a stack

```bash
export ARTEX_PG_DSN='postgresql://USUARIO:SENHA@<container-postgres>:5432/artex?sslmode=disable'
docker compose -f docker-compose.observability.yml up -d

# O Postgres do ARTEX não publica porta no host; ligue-o à rede desta stack:
docker network connect artex-observability_default <container-postgres>

# ARTEX exporta traces só quando um endpoint OTLP está definido
# (OTEL_SDK_DISA`LED=true sempre vence):
export OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
docker compose up -d
```

Grafana: <http://127.0.0.1:3000> (anônimo, Viewer). Use de preferência um papel
Postgres somente leitura no DSN.

```bash
python3 observability/build_dashboard.py          # regenera o JSON
python3 observability/build_dashboard.py --check  # falha se o JSON estiver desatualizado
```

## O que o ARTEX emite (conferido no código)

Spans (`llmrec/otel.go`, `server/tool_usage_otel.go`):

- `chat {model}` (client) com `gen_ai.operation.name=chat`, `gen_ai.provider.name`,
  `gen_ai.request.model`, `gen_ai.conversation.id`, `gen_ai.agent.name`,
  `artex.task.id`, `artex.llm.profile`, `gen_ai.usage.input_tokens`,
  `gen_ai.usage.output_tokens`, cache read/write, `gen_ai.response.finish_reasons`,
  `error.type` (`stream_abandoned`, `canceled`, `_OTHER`).
- `execute_tool {tool}` (internal) com `gen_ai.operation.name=execute_tool`,
  `gen_ai.tool.type`, `gen_ai.tool.name`, `gen_ai.tool.call.id`,
  `gen_ai.agent.name`, `artex.task.id`, `artex.intent.id`, `error.type`
  (`canceled`, `tool_error`, `_OTHER`), `exception.type=panic`.

Conteúdo só entra no span com `OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT=SPAN_ONLY|SPAN_AND_EVENT`:
`gen_ai.output.messages` (e raciocínio só com `ARTEX_OTEL_CAPTURE_REASONING`),
`gen_ai.tool.call.arguments`, `gen_ai.tool.call.result`. Prompts nunca são exportados.
O coletor apaga esses três atributos, e também `gen_ai.prompt`, `gen_ai.completion`,
`gen_ai.input.messages`, `gen_ai.system_instructions`, `gen_ai.tool.definitions`,
`http.request.header.authorization`, `http.request.header.cookie` e `url.query`
(estes últimos o ARTEX não emite hoje; ficam como defesa em profundidade), e faz hash de `enduser.id`.

Dimensões do spanmetrics: `gen_ai.operation.name`, `gen_ai.request.model`,
`gen_ai.agent.name`, `gen_ai.tool.name`, `gen_ai.provider.name`, `error.type`.
`span_name`, `span_kind`, `status_code` e `service_name` já são padrão do conector.

## Ledger (postgres_exporter)

Colunas conferidas em `db/migrations/0002_llm_usage.sql`, `db/migrations/0009_llm_context.sql`
e `db/schema.sql`:

- `llm_usage`: `ts TIMESTAMPTZ`, `task_id TEXT`, `worker`, `model`,
  `profile_name`, `latency_ms`, `input_tokens`, `output_tokens`, `status` (`ok` | `error`).
- `llm_context`: `ts TIMESTAMPTZ`, `task_id`, `worker`, `model`, `profile`,
  `input_tokens`, `tool_result_bytes`, `tools_bytes`. Ligado por padrão
  (`ARTEX_CONTEXT_TELEMETRY=0` desliga).
- `llm_profiles`: `name` (único), `context_window_k INTEGER NOT NULL DEFAULT 0`.

Métricas geradas (o exporter prefixa a coluna com o nome da query):

| Métrica | Significado |
|---|---|
| `artex_context_ratio{task_id}` | pico de `input_tokens` na última hora / (`context_window_k` × 1000); prefere `llm_context`, cai para `llm_usage`; perfis com janela 0 ficam fora |
| `artex_llm_tokens_hourly_tokens{model}` | tokens entrada+saída na última hora |
| `artex_llm_calls_hourly_calls{model,status}` | chamadas por status |
| `artex_llm_calls_hourly_latency_p50_ms` / `_p95_ms` | latência por modelo/status |
| `artex_llm_errors_hourly_errors{model}` | chamadas com `status='error'` |
| `artex_context_bytes_hourly_tool_result_bytes_max{worker,model}` | maior `tool_result_bytes` da hora |

Todas são janelas móveis de 1 hora expostas como gauge; não use `increase()` nelas.

## Ferramentas offline

```bash
# atividade exportada: GET /api/exploration/activity[/history] -> {"items":[ActivityDTO...]}
python3 scripts/observability/context_alerts.py --activity-json task-42.json --window-k 60
#   exit 0 ok · 2 alerta (>=70/85/95%) · 3 nenhuma linha com input_tokens > 0

python3 scripts/observability/redaction_check.py --file out/report.md --canary "$CANARY"
#   exit 0 limpo · 2 achado · 3 ilegível

REVIEW_API=... REVIEW_API_KEY=... REVIEW_MODEL=... \
python3 scripts/observability/report_gate.py --report out/report.md --rules scripts/submission_review/rules/strict-vdp.json
#   exit 0 liberado · 1 lacunas ou credencial/canário · 2 revisor não confiável · 3 setup
python3 scripts/observability/report_gate.py --report out/report.md --skip-review   # só redação
```

Contrato do revisor usado pelo gate (lido em `review.py`): `--report`, `--out`,
`--rules`, `--subject-model`, `--allow-self-review`; sidecar padrão
`<nome>.review.json` (sufixo trocado, ex. `finding.md` → `finding.review.json`);
sidecar é objeto com `review_version`, `submit_ready` e `verdicts`, cada veredito
com `check` e `pass` booleano; exit 0 pronto, 2 lacunas, 3 não confiável, 1 relatório
ilegível. O gate escreve o sidecar num diretório temporário via `--out`, então nunca lê
resultado antigo. O revisor precisa de um endpoint LLM (`REVIEW_API`); sem ele sai 3 e o
gate reprova como não confiável.

`context_alerts` usa `input_tokens` das linhas `kind='result'` da atividade. A listagem
não traz `detail` (carregado sob demanda), então o ranking por ferramenta conta
`summary` e, quando presente, `detail`.

## Testes

```bash
python3 -m unittest discover -s scripts/observability -p 'test_*.py' -v
python3 -m unittest discover -s observability -p 'test_*.py' -v
```

Todos offline. `test_report_gate.py` lê o `review.py` real (flags, checks obrigatórios,
versão) para acusar mudança de contrato.

## O que ainda precisa de ligação no lado Go

- Nenhum span carrega razão de contexto (`artex.context.ratio` não existe). O painel de
  contexto usa o ledger, que não depende de traces.
- Não há atributo de latência até o primeiro token (TTFT) nos spans; só a duração total.
- Não há métricas OTel (só traces); os painéis de taxa/latência vêm do spanmetrics.
- Os painéis de traces ficam vazios enquanto `OTEL_EXPORTER_OTLP_ENDPOINT` não estiver
  definido no ARTEX (export é opt-in).
