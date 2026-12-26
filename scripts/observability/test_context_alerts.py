import io
import json
import pathlib
import sys
import tempfile
import unittest
from contextlib import redirect_stdout, redirect_stderr

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import context_alerts as ca


class WindowTest(unittest.TestCase):
    def test_forms(self):
        for raw in (60, "60", "60k", "60K"):
            self.assertEqual(ca.parse_window_k(raw), 60000)

    def test_absolute(self):
        self.assertEqual(ca.parse_window_k(200000), 200000)

    def test_invalid(self):
        for bad in (None, True, "xx", 0, "-5"):
            with self.assertRaises(ValueError):
                ca.parse_window_k(bad)


class TokensTest(unittest.TestCase):
    def test_real_tokens_only(self):
        self.assertEqual(ca.row_tokens({"input_tokens": 123}), 123)
        self.assertIsNone(ca.row_tokens({"summary": "x" * 1000}))
        self.assertIsNone(ca.row_tokens({"input_tokens": None}))
        self.assertIsNone(ca.row_tokens({"input_tokens": 0}))
        self.assertIsNone(ca.row_tokens({"input_tokens": True}))

    def test_output_tokens_not_used_as_window(self):
        self.assertIsNone(ca.row_tokens({"output_tokens": 5000}))


class RankTest(unittest.TestCase):
    def test_orders_by_bytes(self):
        rows = [{"tool": "shell", "summary": "a" * 100}, {"tool": "http", "summary": "b" * 10}]
        ranked = ca.rank_tools(rows)
        self.assertEqual(ranked[0]["tool"], "shell")
        self.assertEqual(ranked[0]["bytes_per_call"], 100.0)

    def test_detail_counted_utf8(self):
        rows = [{"tool": "t", "summary": "ab", "detail": "çç"}]
        self.assertEqual(ca.rank_tools(rows)[0]["bytes"], 6)

    def test_rows_without_tool_skipped(self):
        self.assertEqual(ca.rank_tools([{"kind": "result", "summary": "x" * 50}]), [])

    def test_stable_on_tie(self):
        rows = [{"tool": "b", "summary": "x"}, {"tool": "a", "summary": "y"}]
        self.assertEqual([r["tool"] for r in ca.rank_tools(rows)], ["a", "b"])


class RatiosTest(unittest.TestCase):
    def test_only_rows_with_tokens(self):
        rows = [{"input_tokens": 30000}, {"summary": "sem token"}]
        self.assertEqual(ca.window_ratios(rows, 60000), [(1, 0.5)])

    def test_line_numbers_follow_original_rows(self):
        rows = [{"summary": "x"}, {"input_tokens": 60000}]
        self.assertEqual(ca.window_ratios(rows, 60000), [(2, 1.0)])


class AlertsTest(unittest.TestCase):
    def test_highest_threshold(self):
        found = ca.alerts([(1, 0.1), (2, 0.72), (3, 0.96)])
        self.assertEqual([a["threshold"] for a in found], [0.70, 0.95])

    def test_one_per_turn(self):
        self.assertEqual(len(ca.alerts([(1, 0.99)])), 1)

    def test_quiet(self):
        self.assertEqual(ca.alerts([(1, 0.2)]), [])


class CliTest(unittest.TestCase):
    def write(self, payload):
        tmp = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False)
        json.dump(payload, tmp)
        tmp.close()
        self.addCleanup(pathlib.Path(tmp.name).unlink, missing_ok=True)
        return tmp.name

    def run_cli(self, argv):
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            return ca.main(argv)

    def test_alert_exit_2(self):
        p = self.write({"items": [{"kind": "result", "input_tokens": 59000}]})
        self.assertEqual(self.run_cli(["--activity-json", p]), 2)

    def test_clean_exit_0(self):
        p = self.write({"items": [{"kind": "result", "input_tokens": 1000}]})
        self.assertEqual(self.run_cli(["--activity-json", p]), 0)

    def test_no_tokens_exit_3_even_if_large(self):
        p = self.write({"items": [{"tool": "shell", "summary": "x" * 90000}]})
        self.assertEqual(self.run_cli(["--activity-json", p]), 3)

    def test_empty_exit_3(self):
        self.assertEqual(self.run_cli(["--activity-json", self.write({"items": []})]), 3)

    def test_bad_window_exit_3(self):
        p = self.write({"items": [{"input_tokens": 1}]})
        self.assertEqual(self.run_cli(["--activity-json", p, "--window-k", "xx"]), 3)

    def test_bad_json_exit_3(self):
        tmp = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False)
        tmp.write("{nope")
        tmp.close()
        self.addCleanup(pathlib.Path(tmp.name).unlink, missing_ok=True)
        self.assertEqual(self.run_cli(["--activity-json", tmp.name]), 3)

    def test_ledger_supplies_tokens(self):
        act = self.write({"items": [{"tool": "shell", "summary": "x"}]})
        led = self.write([{"task_id": "1", "profile": "local", "input_tokens": 57000}])
        self.assertEqual(self.run_cli(["--activity-json", act, "--ledger", led]), 2)

    def test_out_json(self):
        p = self.write({"items": [{"input_tokens": 1000}, {"tool": "shell", "summary": "abc"}]})
        out = p + ".out.json"
        self.addCleanup(pathlib.Path(out).unlink, missing_ok=True)
        self.assertEqual(self.run_cli(["--activity-json", p, "--out", out]), 0)
        doc = json.loads(pathlib.Path(out).read_text())
        self.assertTrue(doc["window_measured"])
        self.assertEqual(doc["tool_result_bytes"][0]["tool"], "shell")


if __name__ == "__main__":
    unittest.main()
