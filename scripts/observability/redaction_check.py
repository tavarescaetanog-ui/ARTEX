#!/usr/bin/env python3
"""Varredura de redação: procura credenciais em texto de relatório/telemetria.

Defensivo: só LÊ o arquivo e reporta onde há algo que parece credencial, sempre
mascarado (nunca imprime o valor inteiro). Suporta canários: strings que o
operador injetou de propósito (ex.: uma senha plantada no alvo) e que não podem
aparecer na saída.

Uso:
  python3 scripts/observability/redaction_check.py --file out/report.md [--canary VALOR ...]

Canários também podem vir da variável REDACTION_CANARIES (um por linha).
Marcadores "ARTEXCANARY<hex>" presentes no texto são detectados pelo padrão
canary_marker mesmo sem serem passados.

Exit: 0 limpo, 2 achado, 3 arquivo ilegível/ausente.
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import sys

EXIT_CLEAN, EXIT_FOUND, EXIT_UNREADABLE = 0, 2, 3

CANARY_MARKER = re.compile(r"\bARTEXCANARY[0-9A-Fa-f]{6,}\b")

PATTERNS: list[tuple[str, re.Pattern[str]]] = [
    ("private_key", re.compile(r"-----BEGIN (?:RSA |EC |DSA |OPENSSH |ENCRYPTED |PGP )?PRIVATE KEY(?: BLOCK)?-----")),
    ("aws_access_key", re.compile(r"\b(?:AKIA|ASIA|ABIA|ACCA)[0-9A-Z]{16}\b")),
    ("github_token", re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{36,255}|github_pat_[A-Za-z0-9_]{22,255})\b")),
    ("slack_token", re.compile(r"\bxox[abprs]-[A-Za-z0-9-]{10,255}\b")),
    ("openai_like_key", re.compile(r"\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{20,255}\b")),
    ("google_api_key", re.compile(r"\bAIza[0-9A-Za-z_-]{35}\b")),
    ("jwt", re.compile(r"\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b")),
    ("bearer_token", re.compile(r"(?i)\b(?:authorization\s*:\s*)?bearer\s+([A-Za-z0-9._~+/=-]{16,})")),
    ("url_credentials", re.compile(r"\b[a-z][a-z0-9+.-]*://[^\s/:@]+:([^\s/:@]+)@[^\s/]+", re.I)),
    ("credential_assignment", re.compile(
        r"(?i)\b(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?token|client[_-]?secret)"
        r"\s*[:=]\s*[\"']?([^\s\"'`,;]{6,})")),
    ("canary_marker", CANARY_MARKER),
]

# Placeholders that a redacted report legitimately contains.
PLACEHOLDERS = re.compile(
    r"^(?:\[?redacted\]?|\*+|<[^>]+>|x{4,}|\[[A-Z_]+\]|__masked__.*|\[masked\])$", re.I)


def mask(value: str) -> str:
    """Mostra no máximo 4 caracteres iniciais e o tamanho; nunca o valor."""
    if len(value) <= 8:
        return "*" * len(value)
    return f"{value[:4]}…({len(value)} chars)"


def canaries_from_env() -> list[str]:
    raw = os.environ.get("REDACTION_CANARIES", "")
    return [line.strip() for line in raw.splitlines() if line.strip()]


def scan_text(text: str, canaries: list[str] | None = None) -> list[dict]:
    """Retorna achados {line, kind, masked}. Canários são procurados literalmente."""
    hits: list[dict] = []
    seen: set[tuple[int, str, int]] = set()
    for lineno, line in enumerate(text.splitlines(), start=1):
        for kind, pattern in PATTERNS:
            for m in pattern.finditer(line):
                value = m.group(1) if m.groups() and m.group(1) is not None else m.group(0)
                if kind == "credential_assignment" and PLACEHOLDERS.match(value):
                    continue
                key = (lineno, kind, m.start())
                if key in seen:
                    continue
                seen.add(key)
                hits.append({"line": lineno, "kind": kind, "masked": mask(value)})
        for canary in canaries or []:
            if canary and canary in line:
                hits.append({"line": lineno, "kind": "canary", "masked": mask(canary)})
    return hits


def render(path: str, hits: list[dict]) -> str:
    out = [f"# Redação — {path}", f"- achados: {len(hits)}"]
    for h in hits:
        out.append(f"  - linha {h['line']}: {h['kind']} {h['masked']}")
    return "\n".join(out)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--file", required=True)
    ap.add_argument("--canary", action="append", default=[])
    ap.add_argument("--json", action="store_true", help="saída JSON")
    args = ap.parse_args(argv)

    path = pathlib.Path(args.file)
    try:
        text = path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        print(f"erro: não consegui ler {path}: {exc}", file=sys.stderr)
        return EXIT_UNREADABLE

    hits = scan_text(text, list(args.canary) + canaries_from_env())
    if args.json:
        print(json.dumps({"file": str(path), "hits": hits}, indent=2))
    else:
        print(render(str(path), hits))
    return EXIT_FOUND if hits else EXIT_CLEAN


if __name__ == "__main__":
    raise SystemExit(main())
