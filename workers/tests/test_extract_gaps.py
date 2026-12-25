#!/usr/bin/env python3
# workers/tests/test_extract_gaps.py
"""Testes da extração de lacunas a partir de um run fake."""
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[1] / "rsi" / "extract_gaps.py"
sys.path.insert(0, str(SCRIPT.parent))
import extract_gaps  # noqa: E402

RUN = [
    {"index": 0, "tool": "ffuf", "skill_slug": "web-content-enum", "status": "tool_missing"},
    {"index": 1, "tool": "sqlmap", "skill_slug": "sqli-discovery", "status": "failed", "error": "exit 4"},
    {"index": 2, "tool": "curl", "skill_slug": "sqli-discovery", "status": "ok", "operator_intervention": True},
    {"index": 3, "tool": "nuclei", "skill_slug": "web-content-enum", "status": "ok", "duration_ms": 400000},
    {"index": 4, "tool": "bash", "status": "ok"},
    {"index": 5, "tool": "ffuf", "skill_slug": "web-content-enum", "status": "tool_missing"},
]


class Extract(unittest.TestCase):
    def test_classifica_todos_os_tipos(self):
        gaps = [l["gap_type"] for l in extract_gaps.extract(RUN, "run-1")]
        for esperado in ("tool_missing", "skill_failure", "manual_intervention", "slow_path"):
            self.assertIn(esperado, gaps)

    def test_deduplica(self):
        lessons = extract_gaps.extract(RUN, "run-1")
        self.assertEqual(len(lessons), 4, lessons)

    def test_passo_sem_skill_ignorado(self):
        lessons = extract_gaps.extract([{"tool": "bash", "status": "failed", "error": "x"}], "r")
        self.assertEqual(lessons, [])

    def test_sempre_pendente(self):
        for lesson in extract_gaps.extract(RUN, "run-1"):
            self.assertEqual(lesson["status"], "pending")
            self.assertEqual(lesson["source_run_id"], "run-1")

    def test_cli_grava_arquivo(self):
        with tempfile.TemporaryDirectory() as tmp:
            src = pathlib.Path(tmp) / "run.json"
            src.write_text(json.dumps(RUN), encoding="utf-8")
            out = pathlib.Path(tmp) / "lessons.json"
            proc = subprocess.run(
                [sys.executable, str(SCRIPT), "--run", str(src), "--run-id", "run-1", "--out", str(out)],
                capture_output=True, text=True, timeout=30)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertEqual(len(json.loads(out.read_text())), 4)

    def test_cli_transcrito_invalido(self):
        with tempfile.TemporaryDirectory() as tmp:
            src = pathlib.Path(tmp) / "run.json"
            src.write_text("{nao json", encoding="utf-8")
            proc = subprocess.run(
                [sys.executable, str(SCRIPT), "--run", str(src), "--run-id", "r",
                 "--out", str(pathlib.Path(tmp) / "o.json")],
                capture_output=True, text=True, timeout=30)
            self.assertNotEqual(proc.returncode, 0)


if __name__ == "__main__":
    unittest.main()
