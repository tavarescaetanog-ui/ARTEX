#!/usr/bin/env python3
"""Alerta de janela de contexto e ranking de inflação por ferramenta.

Entrada: a atividade de uma tarefa exportada pela API do ARTEX
(GET /api/exploration/activity e /history devolvem {"items": [...]}), com as
linhas ActivityDTO: kind, tool, summary, detail (só quando carregado),
input_tokens (presente só em kind='result'). Uma lista pura também é aceita.

Duas saídas independentes, sem estimativa misturada:

  janela   só com contagem de token real (input_tokens). Sem token, a janela
           não é medida e o script sai 3 — não inventa ratio a partir de bytes.
  inflação bytes UTF-8 de resultado por ferramenta (summary + detail), sempre.
           É comparação relativa entre ferramentas, não precisa de token.

Com --ledger, lê também linhas de llm_context (colunas reais: ts, task_id,
worker, model, profile, input_tokens) exportadas como JSON; cada linha com
input_tokens > 0 entra na janela.

Exit: 0 ok, 2 alerta de janela, 3 janela não mensurável.
"""
from __future__ import annotations

import argparse
import json
import pathlib
import sys

DEFAULT_THRESHOLDS = (0.70, 0.85, 0.95)
SIZE_KEYS = ("summary", "detail")


def parse_window_k(raw) -> int:
    """'60', '60k' -> 60000 tokens; valores >= 1000 são tokens absolutos."""
    if isinstance(raw, bool) or raw is None:
        raise ValueError("janela ausente")
    if isinstance(raw, (int, float)):
        value = float(raw)
    else:
        text = str(raw).strip().lower()
        if text.endswith("k"):
            value = float(text[:-1]) * 1000
            if value <= 0:
                raise ValueError("janela não positiva")
            return int(value)
        value = float(text)
    if value <= 0:
        raise ValueError("janela não positiva")
    return int(value * 1000) if value < 1000 else int(value)


def row_tokens(row: dict) -> int | None:
    val = row.get("input_tokens")
    if isinstance(val, bool) or not isinstance(val, (int, float)):
        return None
    if val <= 0:
        return None
    return int(val)


def row_bytes(row: dict) -> int:
    return sum(len(row[k].encode("utf-8")) for k in SIZE_KEYS if isinstance(row.get(k), str))


def tool_of(row: dict) -> str | None:
    val = row.get("tool")
    if isinstance(val, str) and val.strip():
        return val.strip()
    return None


def rank_tools(rows: list[dict]) -> list[dict]:
    """Bytes de resultado por ferramenta. Só linhas que nomeiam uma ferramenta
    (resultados de ferramenta); linhas de texto/uso sem ferramenta ficam fora."""
    buckets: dict[str, dict] = {}
    for row in rows:
        tool = tool_of(row)
        if tool is None:
            continue
        b = buckets.setdefault(tool, {"tool": tool, "calls": 0, "bytes": 0})
        b["calls"] += 1
        b["bytes"] += row_bytes(row)
    ranked = sorted(buckets.values(), key=lambda b: (-b["bytes"], b["tool"]))
    for b in ranked:
        b["bytes_per_call"] = round(b["bytes"] / b["calls"], 1)
    return ranked


def window_ratios(rows: list[dict], window: int) -> list[tuple[int, float]]:
    """(linha, ratio) só para linhas com input_tokens real."""
    out = []
    for index, row in enumerate(rows, start=1):
        tokens = row_tokens(row)
        if tokens is None:
            continue
        out.append((index, round(tokens / window, 4)))
    return out


def alerts(ratios: list[tuple[int, float]], thresholds=DEFAULT_THRESHOLDS) -> list[dict]:
    """Um alerta por linha, no maior limiar cruzado."""
    out = []
    for turn, ratio in ratios:
        crossed = [t for t in thresholds if ratio >= t]
        if crossed:
            out.append({"turn": turn, "ratio": ratio, "threshold": max(crossed)})
    return out


def load_rows(path: pathlib.Path) -> list[dict]:
    raw = json.loads(path.read_text(encoding="utf-8"))
    rows = raw.get("items") if isinstance(raw, dict) else raw
    if not isinstance(rows, list):
        return []
    return [r for r in rows if isinstance(r, dict)]


def build_report(rows: list[dict], ledger: list[dict], window: int) -> dict:
    ratios = window_ratios(rows + ledger, window)
    found = alerts(ratios)
    return {
        "window_tokens": window,
        "window_measured": bool(ratios),
        "turns_measured": len(ratios),
        "peak_ratio": max((r for _, r in ratios), default=0.0),
        "alerts": found,
        "tool_result_bytes": rank_tools(rows)[:10],
    }


def render(report: dict) -> str:
    lines = [f"# Contexto — janela {report['window_tokens']} tokens"]
    if report["window_measured"]:
        lines.append(f"- linhas com token: {report['turns_measured']}  pico: {report['peak_ratio']:.1%}")
        lines.append(f"- alertas: {len(report['alerts'])}")
        for a in report["alerts"]:
            lines.append(f"  - linha {a['turn']}: {a['ratio']:.1%} (>= {a['threshold']:.0%})")
    else:
        lines.append("- janela NÃO mensurada: nenhuma linha trouxe input_tokens > 0")
    lines.append("- inflação por ferramenta (bytes UTF-8 de summary+detail):")
    for b in report["tool_result_bytes"]:
        lines.append(f"  - {b['tool']}: {b['bytes']}b em {b['calls']} linha(s), {b['bytes_per_call']}b/linha")
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--activity-json", required=True)
    ap.add_argument("--ledger", default="", help="JSON de linhas llm_context (opcional)")
    ap.add_argument("--window-k", default="60", help="janela em K tokens (60, 60k) ou tokens (>=1000)")
    ap.add_argument("--out", default="")
    args = ap.parse_args(argv)

    try:
        window = parse_window_k(args.window_k)
    except ValueError as exc:
        print(f"erro: --window-k inválido ({exc})", file=sys.stderr)
        return 3
    try:
        rows = load_rows(pathlib.Path(args.activity_json))
        ledger = load_rows(pathlib.Path(args.ledger)) if args.ledger else []
    except (OSError, ValueError) as exc:
        print(f"erro: entrada ilegível ({exc})", file=sys.stderr)
        return 3
    if not rows and not ledger:
        print("sem linhas de atividade", file=sys.stderr)
        return 3

    report = build_report(rows, ledger, window)
    print(render(report))
    if args.out:
        pathlib.Path(args.out).write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    if not report["window_measured"]:
        return 3
    return 2 if report["alerts"] else 0


if __name__ == "__main__":
    raise SystemExit(main())
