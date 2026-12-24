import io
import json
import pathlib
import sys
import tempfile
import unittest
from contextlib import redirect_stdout, redirect_stderr

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import build_dashboard as bd


class BuildTest(unittest.TestCase):
    def setUp(self):
        self.dash = bd.build()

    def test_valid(self):
        self.assertEqual(bd.validate(self.dash), [])

    def test_serializable(self):
        json.loads(bd.dumps(self.dash))

    def test_unique_ids(self):
        ids = [p["id"] for p in self.dash["panels"]]
        self.assertEqual(len(ids), len(set(ids)))

    def test_context_panel_from_ledger(self):
        exprs = [t["expr"] for p in self.dash["panels"] for t in p["targets"]]
        self.assertTrue(any("artex_context_ratio" in e for e in exprs))

    def test_no_invented_context_attribute(self):
        self.assertNotIn("artex.context.ratio", bd.dumps(self.dash))
        self.assertNotIn("artex_context_ratio_ratio", bd.dumps(self.dash))

    def test_detects_unknown_metric(self):
        d = bd.build()
        d["panels"][0]["targets"][0]["expr"] = "sum(made_up_metric)"
        self.assertTrue(any("desconhecida" in e for e in bd.validate(d)))

    def test_detects_duplicate_id(self):
        d = bd.build()
        d["panels"][1]["id"] = d["panels"][0]["id"]
        self.assertIn("ids de painel duplicados", bd.validate(d))

    def test_detects_overflow(self):
        d = bd.build()
        d["panels"][0]["gridPos"] = {"x": 20, "y": 0, "w": 8, "h": 8}
        self.assertTrue(any("grade" in e for e in bd.validate(d)))


class CliTest(unittest.TestCase):
    def run_cli(self, argv):
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            return bd.main(argv)

    def test_write_then_check(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        out = str(pathlib.Path(d.name) / "dash.json")
        self.assertEqual(self.run_cli(["--out", out]), 0)
        self.assertEqual(self.run_cli(["--out", out, "--check"]), 0)
        pathlib.Path(out).write_text("{}", encoding="utf-8")
        self.assertEqual(self.run_cli(["--out", out, "--check"]), 1)

    def test_check_missing(self):
        self.assertEqual(self.run_cli(["--out", "/nonexistent/d.json", "--check"]), 1)

    def test_committed_dashboard_up_to_date(self):
        self.assertEqual(self.run_cli(["--check"]), 0)


class QueriesContractTest(unittest.TestCase):
    """As queries só podem citar colunas que existem nas migrações."""

    repo = pathlib.Path(__file__).resolve().parents[1]

    def test_columns_exist(self):
        q = (self.repo / "observability" / "postgres-queries.yaml").read_text(encoding="utf-8")
        usage = (self.repo / "db" / "migrations" / "0002_llm_usage.sql").read_text(encoding="utf-8")
        ctx = (self.repo / "db" / "migrations" / "0009_llm_context.sql").read_text(encoding="utf-8")
        schema = (self.repo / "db" / "schema.sql").read_text(encoding="utf-8")
        for col in ("ts ", "task_id", "model", "profile_name", "latency_ms", "input_tokens", "output_tokens", "status"):
            self.assertIn(col, usage)
        for col in ("profile ", "tool_result_bytes", "tools_bytes", "worker"):
            self.assertIn(col, ctx)
        self.assertIn("context_window_k", schema)
        self.assertIn("ts             TIMESTAMPTZ", usage)
        self.assertNotIn("u.ts_created", q)
        self.assertIn("p.name = calls.profile_name", q)

    def test_collector_dimensions_are_emitted(self):
        cfg = (self.repo / "observability" / "otel-collector.yaml").read_text(encoding="utf-8")
        genai = (self.repo / "telemetry" / "genai.go").read_text(encoding="utf-8")
        block = cfg.split("dimensions:", 1)[1].split("metrics_expiration", 1)[0]
        dims = [line.split("- name:", 1)[1].strip() for line in block.splitlines() if "- name:" in line]
        self.assertTrue(dims)
        for d in dims:
            self.assertIn(f'"{d}"', genai, d)
        self.assertNotIn("artex.context.ratio", cfg)


if __name__ == "__main__":
    unittest.main()
