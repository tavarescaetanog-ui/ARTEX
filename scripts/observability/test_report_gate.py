import ast
import copy
import io
import json
import pathlib
import sys
import tempfile
import unittest
from contextlib import redirect_stdout, redirect_stderr
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import report_gate as rg

CHECKS = sorted(rg.REQUIRED_CHECKS)


def doc(fail=(), **over):
    verdicts = [{"check": c, "pass": c not in fail, "rule": "r", "reason": "why", "fix": "fix"} for c in CHECKS]
    d = {"review_version": "review-v1", "rules_file": "strict-vdp.json", "reviewer_model": "m",
         "submit_ready": not fail, "failed_checks": [v for v in verdicts if not v["pass"]],
         "verdicts": verdicts}
    d.update(over)
    return d


class SchemaTest(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(len(rg.validate_doc(doc())), 7)

    def test_rejects_bare_array(self):
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(doc()["verdicts"])

    def test_rejects_non_boolean(self):
        d = doc()
        d["verdicts"][0]["pass"] = "yes"
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(d)

    def test_rejects_name_instead_of_check(self):
        d = doc()
        d["verdicts"][0]["name"] = d["verdicts"][0].pop("check")
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(d)

    def test_rejects_duplicate(self):
        d = doc()
        d["verdicts"].append(copy.deepcopy(d["verdicts"][0]))
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(d)

    def test_rejects_unknown_check(self):
        d = doc()
        d["verdicts"][0]["check"] = "made_up"
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(d)

    def test_rejects_missing_check(self):
        d = doc()
        d["verdicts"].pop()
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(d)

    def test_rejects_inconsistent_submit_ready(self):
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(doc(fail=["eligibility"], submit_ready=True))

    def test_rejects_wrong_version(self):
        with self.assertRaises(rg.SchemaError):
            rg.validate_doc(doc(review_version="review-v2"))

    def test_rejects_missing_file(self):
        with self.assertRaises(rg.SchemaError):
            rg.load_verdicts(pathlib.Path("/nonexistent/x.review.json"))


class ContractTest(unittest.TestCase):
    """Prende o gate ao review.py real: se o revisor mudar, este teste acusa."""

    @classmethod
    def setUpClass(cls):
        cls.src = rg.REVIEWER.read_text(encoding="utf-8")
        cls.tree = ast.parse(cls.src)

    def consts(self, name):
        for node in self.tree.body:
            if isinstance(node, ast.Assign) and any(getattr(t, "id", "") == name for t in node.targets):
                return ast.literal_eval(node.value)
        self.fail(f"{name} não encontrado em review.py")

    def flags(self):
        found = set()
        for node in ast.walk(self.tree):
            if isinstance(node, ast.Call) and getattr(node.func, "attr", "") == "add_argument":
                for a in node.args:
                    if isinstance(a, ast.Constant) and str(a.value).startswith("--"):
                        found.add(a.value)
        return found

    def test_reviewer_exists(self):
        self.assertTrue(rg.REVIEWER.is_file())

    def test_flags(self):
        self.assertTrue({"--report", "--out", "--rules", "--subject-model", "--allow-self-review"} <= self.flags())

    def test_required_checks_match(self):
        self.assertEqual(set(self.consts("REQUIRED_CHECKS")), set(rg.REQUIRED_CHECKS))

    def test_version_matches(self):
        self.assertEqual(self.consts("REVIEW_VERSION"), rg.REVIEW_VERSION)

    def test_verdict_key_is_check(self):
        self.assertIn('item.get("check")', self.src)
        self.assertIn('with_suffix(".review.json")', self.src)

    def test_default_sidecar_name(self):
        self.assertEqual(rg.default_sidecar(pathlib.Path("finding.md")).name, "finding.review.json")


class MainTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)
        self.report = pathlib.Path(self.dir.name) / "report.md"
        self.report.write_text("relatorio limpo", encoding="utf-8")
        patcher = mock.patch.object(rg, "run_review")
        self.run_review = patcher.start()
        self.addCleanup(patcher.stop)

    def fake(self, rc, payload):
        def _run(report, out, *a, **k):
            if payload is not None:
                out.write_text(payload if isinstance(payload, str) else json.dumps(payload), encoding="utf-8")
            return rc
        self.run_review.side_effect = _run

    def run_cli(self, *extra):
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            return rg.main(["--report", str(self.report), *extra])

    def test_clean_passes(self):
        self.fake(0, doc())
        self.assertEqual(self.run_cli(), rg.EXIT_OK)

    def test_gap_fails(self):
        self.fake(2, doc(fail=["impact_measured"]))
        self.assertEqual(self.run_cli(), rg.EXIT_GAPS)

    def test_rc2_without_gap_still_fails(self):
        self.fake(2, doc())
        self.assertEqual(self.run_cli(), rg.EXIT_GAPS)

    def test_untrusted_rc(self):
        self.fake(3, None)
        self.assertEqual(self.run_cli(), rg.EXIT_UNTRUSTED)

    def test_report_read_error_rc1_untrusted(self):
        self.fake(1, None)
        self.assertEqual(self.run_cli(), rg.EXIT_UNTRUSTED)

    def test_schema_error_is_untrusted(self):
        self.fake(0, "sem json")
        self.assertEqual(self.run_cli(), rg.EXIT_UNTRUSTED)

    def test_missing_sidecar_is_untrusted(self):
        self.fake(0, None)
        self.assertEqual(self.run_cli(), rg.EXIT_UNTRUSTED)

    def test_redaction_hit_fails(self):
        self.fake(0, doc())
        self.report.write_text("key AKIAABCDEFGHIJKLMNOP", encoding="utf-8")
        self.assertEqual(self.run_cli(), rg.EXIT_GAPS)

    def test_canary_fails(self):
        self.fake(0, doc())
        self.report.write_text("senha plantada zz-canary-1", encoding="utf-8")
        self.assertEqual(self.run_cli("--canary", "zz-canary-1"), rg.EXIT_GAPS)

    def test_skip_review_only_redaction(self):
        self.assertEqual(self.run_cli("--skip-review"), rg.EXIT_OK)
        self.run_review.assert_not_called()

    def test_missing_report_setup(self):
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            self.assertEqual(rg.main(["--report", str(self.report) + ".nope"]), rg.EXIT_SETUP)

    def test_stale_sidecar_ignored(self):
        stale = rg.default_sidecar(self.report)
        stale.write_text(json.dumps(doc()), encoding="utf-8")
        self.fake(0, None)  # reviewer exits 0 but writes nothing
        self.assertEqual(self.run_cli(), rg.EXIT_UNTRUSTED)


class RealReviewerTest(unittest.TestCase):
    """Roda o review.py real sem REVIEW_API: ele sai 3 antes de qualquer rede."""

    def test_real_reviewer_without_env_is_untrusted(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        report = pathlib.Path(d.name) / "r.md"
        report.write_text("# r", encoding="utf-8")
        env = {k: v for k, v in rg.os.environ.items() if not k.startswith("REVIEW_")}
        with mock.patch.dict(rg.os.environ, env, clear=True), \
                redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            self.assertEqual(rg.main(["--report", str(report)]), rg.EXIT_UNTRUSTED)


if __name__ == "__main__":
    unittest.main()
