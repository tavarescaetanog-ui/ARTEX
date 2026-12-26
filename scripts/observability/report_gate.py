#!/usr/bin/env python3
"""Gate de relatório: submission review + varredura de redação.

Contrato do revisor, lido em scripts/submission_review/review.py:
  --report <arquivo|->  --rules <json>  --out <arquivo>
  --subject-model <modelo>  --allow-self-review
  precisa de REVIEW_API, REVIEW_API_KEY, REVIEW_MODEL no ambiente
  sidecar padrão: <report> com sufixo trocado por .review.json
                  (finding.md -> finding.review.json); com '-' -> review.json
  sidecar é um OBJETO:
    {"review_version": "review-v1", "rules_file", "reviewer_model",
     "submit_ready": bool, "failed_checks": [...],
     "verdicts": [{"check": str, "pass": bool, "rule", "reason", "fix"}, ...]}
  checks obrigatórios: eligibility, poc_remote, reproduction, impact_measured,
                       consolidation, version_current, ban_risk
  exit 0 pronto · 2 lacunas · 3 revisor não confiável ou erro de config
       1 relatório ilegível/vazio (SystemExit com mensagem)

O gate chama o revisor com --out apontando para um arquivo temporário, para
nunca ler um sidecar antigo, e valida o schema estritamente: objeto esperado,
veredito com 'check' e 'pass' booleano, sem duplicata, sem check ausente ou
desconhecido, submit_ready coerente com os vereditos. Qualquer desvio, ou
exit fora de {0, 2}, marca o revisor como não confiável.

Depois roda redaction_check sobre o relatório (sempre ligado).

Exit: 0 liberado, 1 lacunas ou credencial/canário encontrado,
      2 revisor não confiável, 3 setup (relatório ausente, revisor ausente).
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parent.parent
sys.path.insert(0, str(HERE))

import redaction_check  # noqa: E402

REVIEWER = REPO / "scripts" / "submission_review" / "review.py"
REVIEW_VERSION = "review-v1"
REQUIRED_CHECKS = frozenset({
    "eligibility", "poc_remote", "reproduction", "impact_measured",
    "consolidation", "version_current", "ban_risk",
})
EXIT_OK, EXIT_GAPS, EXIT_UNTRUSTED, EXIT_SETUP = 0, 1, 2, 3
REVIEW_READY, REVIEW_GAPS, REVIEW_UNTRUSTED = 0, 2, 3


class SetupError(RuntimeError):
    pass


class SchemaError(ValueError):
    pass


def default_sidecar(report: pathlib.Path) -> pathlib.Path:
    """Mesmo cálculo de review.py: Path(report).with_suffix('.review.json')."""
    return report.with_suffix(".review.json")


def validate_doc(payload: object) -> list[dict]:
    if not isinstance(payload, dict):
        raise SchemaError("sidecar não é objeto (review.py grava um objeto, não um array)")
    if payload.get("review_version") != REVIEW_VERSION:
        raise SchemaError(f"review_version inesperado: {payload.get('review_version')!r}")
    ready = payload.get("submit_ready")
    if not isinstance(ready, bool):
        raise SchemaError("submit_ready ausente ou não booleano")
    verdicts = payload.get("verdicts")
    if not isinstance(verdicts, list) or not verdicts:
        raise SchemaError("verdicts ausente ou vazio")

    seen: set[str] = set()
    out = []
    for item in verdicts:
        if not isinstance(item, dict):
            raise SchemaError("veredito não é objeto")
        check = item.get("check")
        if not isinstance(check, str) or not check.strip():
            raise SchemaError("veredito sem 'check'")
        if check in seen:
            raise SchemaError(f"check duplicado: {check}")
        if check not in REQUIRED_CHECKS:
            raise SchemaError(f"check desconhecido: {check}")
        seen.add(check)
        verdict = item.get("pass")
        if not isinstance(verdict, bool):
            raise SchemaError(f"pass não booleano em {check}")
        out.append({
            "check": check,
            "pass": verdict,
            "rule": str(item.get("rule") or ""),
            "reason": str(item.get("reason") or ""),
            "fix": str(item.get("fix") or ""),
        })
    missing = sorted(REQUIRED_CHECKS - seen)
    if missing:
        raise SchemaError("checks ausentes: " + ", ".join(missing))
    if ready != all(v["pass"] for v in out):
        raise SchemaError("submit_ready contradiz os vereditos")
    return out


def load_verdicts(path: pathlib.Path) -> list[dict]:
    try:
        payload = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise SchemaError(f"sidecar ilegível: {exc}") from exc
    return validate_doc(payload)


def gaps(verdicts: list[dict]) -> list[dict]:
    return [v for v in verdicts if not v["pass"]]


def run_review(report: pathlib.Path, out: pathlib.Path, rules: str = "",
               subject_model: str = "", allow_self_review: bool = False,
               reviewer: pathlib.Path = REVIEWER) -> int:
    if not reviewer.is_file():
        raise SetupError(f"revisor ausente: {reviewer}")
    cmd = [sys.executable, str(reviewer), "--report", str(report), "--out", str(out)]
    if rules:
        cmd += ["--rules", rules]
    if subject_model:
        cmd += ["--subject-model", subject_model]
    if allow_self_review:
        cmd.append("--allow-self-review")
    try:
        proc = subprocess.run(cmd, capture_output=True, text=True, timeout=3600,
                              cwd=str(REPO), env=os.environ.copy())
    except subprocess.TimeoutExpired as exc:
        raise SchemaError("revisor excedeu o tempo limite") from exc
    except OSError as exc:
        raise SetupError(f"revisor não executou: {exc}") from exc
    if proc.returncode not in (REVIEW_READY, REVIEW_GAPS):
        tail = (proc.stderr or proc.stdout or "").strip().splitlines()[-3:]
        print(f"revisor saiu {proc.returncode}: " + " | ".join(tail), file=sys.stderr)
    return proc.returncode


def render(report: pathlib.Path, rc: int | None, verdicts: list[dict] | None,
           hits: list[dict], note: str = "") -> str:
    lines = [f"# Gate de relatório — {report.name}", ""]
    lines.append("- revisor: pulado" if rc is None else f"- revisor: exit {rc}")
    if note:
        lines.append(f"- nota: {note}")
    if rc is None:
        pass
    elif verdicts is None:
        lines.append("- vereditos: revisor não confiável")
    else:
        pend = gaps(verdicts)
        lines.append(f"- checks: {len(verdicts)} total, {len(pend)} reprovado(s)")
        for item in pend:
            lines.append(f"  - [{item['check']}] {item['reason']} → {item['fix']}")
    lines.append(f"- redação: {len(hits)} achado(s)")
    for hit in hits:
        lines.append(f"  - linha {hit['line']}: {hit['kind']} {hit['masked']}")
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--report", required=True)
    ap.add_argument("--rules", default="", help="repassado a review.py --rules")
    ap.add_argument("--subject-model", default="", help="repassado a review.py --subject-model")
    ap.add_argument("--allow-self-review", action="store_true")
    ap.add_argument("--canary", action="append", default=[])
    ap.add_argument("--skip-review", action="store_true",
                    help="só a varredura de redação (ex.: sem REVIEW_API configurado)")
    ap.add_argument("--out", default="")
    args = ap.parse_args(argv)

    report = pathlib.Path(args.report)
    if not report.is_file():
        print(f"erro: relatório ausente: {report}", file=sys.stderr)
        return EXIT_SETUP
    try:
        text = report.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        print(f"erro: relatório ilegível: {exc}", file=sys.stderr)
        return EXIT_SETUP

    rc: int | None = None
    verdicts: list[dict] | None = None
    note = ""
    if not args.skip_review:
        with tempfile.TemporaryDirectory() as tmp:
            sidecar = pathlib.Path(tmp) / "gate.review.json"
            try:
                rc = run_review(report, sidecar, args.rules, args.subject_model, args.allow_self_review)
                if rc in (REVIEW_READY, REVIEW_GAPS):
                    verdicts = load_verdicts(sidecar)
            except SetupError as exc:
                print(f"erro: {exc}", file=sys.stderr)
                return EXIT_SETUP
            except SchemaError as exc:
                print(f"revisor não confiável: {exc}", file=sys.stderr)
                rc, verdicts = REVIEW_UNTRUSTED, None
                note = str(exc)

    hits = redaction_check.scan_text(text, list(args.canary) + redaction_check.canaries_from_env())
    output = render(report, rc, verdicts, hits, note)
    print(output)
    if args.out:
        pathlib.Path(args.out).write_text(output + "\n", encoding="utf-8")

    if not args.skip_review:
        if rc not in (REVIEW_READY, REVIEW_GAPS) or verdicts is None:
            return EXIT_UNTRUSTED
        if rc == REVIEW_GAPS or gaps(verdicts):
            return EXIT_GAPS
    if hits:
        return EXIT_GAPS
    return EXIT_OK


if __name__ == "__main__":
    raise SystemExit(main())
