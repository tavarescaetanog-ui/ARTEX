#!/usr/bin/env python3
"""Gera o dashboard Grafana da observabilidade do ARTEX a partir das métricas
confirmadas no código.

Fontes:
  spanmetrics (coletor OTel) — dimensões confirmadas em telemetry/genai.go,
    llmrec/otel.go e server/tool_usage_otel.go: span_name, span_kind,
    status_code, gen_ai_operation_name, gen_ai_request_model, gen_ai_agent_name,
    gen_ai_tool_name, gen_ai_provider_name, error_type.
  ledger (postgres_exporter) — observability/postgres-queries.yaml sobre
    llm_usage, llm_context e llm_profiles.

Uso:
  python3 observability/build_dashboard.py          # escreve grafana/dashboards/artex-observability.json
  python3 observability/build_dashboard.py --check  # só valida (JSON em dia e estrutura)
"""
from __future__ import annotations

import argparse
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
OUT = HERE / "grafana" / "dashboards" / "artex-observability.json"

PROM = {"type": "prometheus", "uid": "prometheus"}

CALLS = "traces_span_metrics_calls_total"
BUCKET = "traces_span_metrics_duration_milliseconds_bucket"

# Métricas que o dashboard pode consultar. Qualquer outra é erro de validação.
KNOWN_METRICS = {
    CALLS,
    BUCKET,
    "artex_context_ratio",
    "artex_llm_tokens_hourly_tokens",
    "artex_llm_calls_hourly_calls",
    "artex_llm_calls_hourly_latency_p50_ms",
    "artex_llm_calls_hourly_latency_p95_ms",
    "artex_llm_errors_hourly_errors",
    "artex_context_bytes_hourly_tool_result_bytes_max",
}


def target(expr: str, legend: str = "", ref: str = "A") -> dict:
    return {"datasource": PROM, "expr": expr, "legendFormat": legend, "refId": ref}


def panel(pid: int, title: str, kind: str, targets: list[dict], unit: str,
          x: int, y: int, w: int, h: int, thresholds: list[dict] | None = None,
          description: str = "") -> dict:
    p = {
        "id": pid, "title": title, "type": kind, "datasource": PROM,
        "targets": targets, "gridPos": {"x": x, "y": y, "w": w, "h": h},
        "fieldConfig": {"defaults": {"unit": unit}, "overrides": []},
    }
    if thresholds:
        p["fieldConfig"]["defaults"]["thresholds"] = {"mode": "absolute", "steps": thresholds}
        p["fieldConfig"]["defaults"]["color"] = {"mode": "thresholds"}
    if description:
        p["description"] = description
    return p


def quantile(q: str, by: str, selector: str) -> str:
    return (f"histogram_quantile({q}, sum by (le, {by}) "
            f"(rate({BUCKET}{{{selector}}}[5m])))")


def build() -> dict:
    panels = [
        panel(1, "Chamadas LLM por papel (5m)", "timeseries",
              [target(f'sum by (gen_ai_agent_name) (rate({CALLS}{{gen_ai_operation_name="chat"}}[5m]))',
                      "{{gen_ai_agent_name}}")],
              "reqps", 0, 0, 12, 8),
        panel(2, "Latência LLM p50/p95 por papel", "timeseries",
              [target(quantile("0.50", "gen_ai_agent_name", 'gen_ai_operation_name="chat"'),
                      "p50 {{gen_ai_agent_name}}", "A"),
               target(quantile("0.95", "gen_ai_agent_name", 'gen_ai_operation_name="chat"'),
                      "p95 {{gen_ai_agent_name}}", "B")],
              "ms", 12, 0, 12, 8),
        panel(3, "Erros por tipo (error.type)", "timeseries",
              [target(f'sum by (error_type) (rate({CALLS}{{error_type!=""}}[5m]))', "{{error_type}}")],
              "reqps", 0, 8, 12, 8,
              description="error.type é de baixa cardinalidade e nunca carrega texto de erro."),
        panel(4, "Contexto: pico da última hora", "stat",
              [target("max(artex_context_ratio)")],
              "percentunit", 12, 8, 6, 8,
              [{"color": "green", "value": None}, {"color": "orange", "value": 0.70},
               {"color": "red", "value": 0.90}],
              "Do ledger (llm_context/llm_usage sobre llm_profiles.context_window_k)."),
        panel(5, "Erros LLM na última hora (ledger)", "stat",
              [target("sum(artex_llm_errors_hourly_errors)")],
              "short", 18, 8, 6, 8,
              [{"color": "green", "value": None}, {"color": "red", "value": 1}]),
        panel(6, "Sucesso por ferramenta", "timeseries",
              [target(f'sum by (gen_ai_tool_name) (rate({CALLS}'
                      f'{{gen_ai_operation_name="execute_tool", status_code!="STATUS_CODE_ERROR"}}[5m]))'
                      f' / sum by (gen_ai_tool_name) (rate({CALLS}{{gen_ai_operation_name="execute_tool"}}[5m]))',
                      "{{gen_ai_tool_name}}")],
              "percentunit", 0, 16, 12, 8),
        panel(7, "Latência de ferramenta p95", "timeseries",
              [target(quantile("0.95", "gen_ai_tool_name", 'gen_ai_operation_name="execute_tool"'),
                      "{{gen_ai_tool_name}}")],
              "ms", 12, 16, 12, 8),
        panel(8, "Ratio de janela por tarefa", "timeseries",
              [target("artex_context_ratio", "task={{task_id}}")],
              "percentunit", 0, 24, 12, 8,
              description="Pico de input_tokens na última hora / (context_window_k*1000)."),
        panel(9, "Tokens por modelo (última hora)", "timeseries",
              [target("artex_llm_tokens_hourly_tokens", "{{model}}")],
              "short", 12, 24, 12, 8),
        panel(10, "Latência LLM p50/p95 por modelo (ledger)", "timeseries",
              [target("max by (model) (artex_llm_calls_hourly_latency_p50_ms)", "p50 {{model}}", "A"),
               target("max by (model) (artex_llm_calls_hourly_latency_p95_ms)", "p95 {{model}}", "B")],
              "ms", 0, 32, 12, 8),
        panel(11, "Bytes de resultado de ferramenta (máx./hora)", "timeseries",
              [target("artex_context_bytes_hourly_tool_result_bytes_max", "{{worker}} / {{model}}")],
              "bytes", 12, 32, 12, 8,
              description="llm_context.tool_result_bytes: só tamanho, nunca conteúdo."),
    ]
    return {
        "uid": "artex-observability",
        "title": "ARTEX — observabilidade LLM",
        "tags": ["artex", "llm", "observability"],
        "timezone": "browser",
        "schemaVersion": 39,
        "refresh": "30s",
        "time": {"from": "now-6h", "to": "now"},
        "panels": panels,
    }


def metric_names(expr: str) -> set[str]:
    import re
    # rótulos dentro de {...} e de by (...) não são métricas
    expr = re.sub(r"\{[^}]*\}", "", expr)
    expr = re.sub(r"\b(?:by|without)\s*\([^)]*\)", "", expr)
    names = set()
    for m in re.finditer(r"\b([a-zA-Z_:][a-zA-Z0-9_:]*)\s*(?:\{|\[|$|\))", expr):
        names.add(m.group(1))
    funcs = {"sum", "max", "min", "rate", "increase", "histogram_quantile", "by", "le", "avg"}
    return {n for n in names if n not in funcs}


def validate(dash: dict) -> list[str]:
    errors: list[str] = []
    panels = dash.get("panels")
    if not isinstance(panels, list) or not panels:
        return ["dashboard sem painéis"]
    ids = [p.get("id") for p in panels]
    if len(ids) != len(set(ids)):
        errors.append("ids de painel duplicados")
    for p in panels:
        g = p.get("gridPos", {})
        if g.get("x", 0) + g.get("w", 0) > 24:
            errors.append(f"painel {p.get('id')} passa da grade de 24 colunas")
        if not p.get("targets"):
            errors.append(f"painel {p.get('id')} sem query")
        for t in p.get("targets", []):
            unknown = metric_names(t.get("expr", "")) - KNOWN_METRICS
            if unknown:
                errors.append(f"painel {p.get('id')} usa métrica desconhecida: {sorted(unknown)}")
    if not dash.get("uid"):
        errors.append("uid ausente")
    return errors


def dumps(dash: dict) -> str:
    return json.dumps(dash, indent=2, ensure_ascii=False) + "\n"


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--out", default=str(OUT))
    args = ap.parse_args(argv)

    dash = build()
    errors = validate(dash)
    if errors:
        for e in errors:
            print("erro:", e, file=sys.stderr)
        return 1
    out = pathlib.Path(args.out)
    if args.check:
        if not out.is_file():
            print(f"erro: {out} não existe; rode sem --check", file=sys.stderr)
            return 1
        if out.read_text(encoding="utf-8") != dumps(dash):
            print(f"erro: {out} está desatualizado; rode sem --check", file=sys.stderr)
            return 1
        print(f"ok: {len(dash['panels'])} painéis, dashboard em dia")
        return 0
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(dumps(dash), encoding="utf-8")
    print(f"escrito {out} ({len(dash['panels'])} painéis)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
