#!/usr/bin/env python3
# workers/rsi/extract_gaps.py
"""Extrator de lacunas de um run. Lê transcrito JSON, emite lições pendentes."""
import argparse
import json
import sys
from pathlib import Path

GAP_TYPES = {
    "tool_missing": 0.9,
    "skill_failure": 0.6,
    "manual_intervention": 0.5,
    "slow_path": 0.4,
}
SLOW_MS = 300_000
EXIT_BAD_ARGS = 2


def classify(step):
    status = step.get("status", "")
    if status == "tool_missing":
        return "tool_missing"
    if status == "failed" and step.get("error"):
        return "skill_failure"
    if step.get("operator_intervention"):
        return "manual_intervention"
    if step.get("duration_ms", 0) > SLOW_MS:
        return "slow_path"
    return None


def build_trigger(gap, step):
    tool = step.get("tool", "?")
    if gap == "tool_missing":
        return f"{tool} ausente no worker"
    if gap == "skill_failure":
        return f"{tool} falhou: {step.get('error', '')}"[:160]
    if gap == "manual_intervention":
        return f"operador precisou intervir em {tool}"
    return f"{tool} levou {step.get('duration_ms', 0) // 1000}s"


def extract(steps, run_id):
    out, seen = [], set()
    for step in steps:
        skill = step.get("skill_slug", "")
        if not skill:
            continue
        gap = classify(step)
        if gap is None:
            continue
        trigger = build_trigger(gap, step)
        key = (skill, gap, trigger)
        if key in seen:
            continue
        seen.add(key)
        lesson = {
            "skill_slug": skill,
            "gap_type": gap,
            "trigger": trigger,
            "confidence": GAP_TYPES[gap],
            "source_run_id": run_id,
            "status": "pending",
            "what_worked": "intervencao manual resolveu" if gap == "manual_intervention" else "",
            "what_failed": step.get("error", "") if gap == "skill_failure" else "",
        }
        out.append(lesson)
    return out


def load_steps(path):
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    if isinstance(data, dict):
        data = data.get("steps", [])
    if not isinstance(data, list):
        raise ValueError("transcrito deve ser uma lista de passos")
    return data


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--run", required=True, help="transcrito JSON do run")
    ap.add_argument("--run-id", required=True)
    ap.add_argument("--out", required=True, help="arquivo JSON de saída")
    try:
        args = ap.parse_args(argv)
    except SystemExit:
        return EXIT_BAD_ARGS
    if not args.run_id:
        print("run id vazio", file=sys.stderr)
        return EXIT_BAD_ARGS
    try:
        steps = load_steps(args.run)
    except (OSError, ValueError) as e:
        print(f"transcrito inválido: {e}", file=sys.stderr)
        return EXIT_BAD_ARGS
    lessons = extract(steps, args.run_id)
    Path(args.out).write_text(json.dumps(lessons, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"licoes={len(lessons)} out={args.out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
