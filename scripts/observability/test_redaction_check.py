import io
import json
import os
import pathlib
import sys
import tempfile
import unittest
from contextlib import redirect_stdout, redirect_stderr

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import redaction_check as rc


def kinds(text, canaries=None):
    return sorted(h["kind"] for h in rc.scan_text(text, canaries))


class PatternTest(unittest.TestCase):
    def test_aws(self):
        self.assertIn("aws_access_key", kinds("key AKIAABCDEFGHIJKLMNOP here"))

    def test_github(self):
        self.assertIn("github_token", kinds("ghp_" + "a" * 36))
        self.assertIn("github_token", kinds("github_pat_" + "B" * 30))

    def test_jwt(self):
        jwt = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
        self.assertIn("jwt", kinds("token " + jwt))

    def test_private_key(self):
        self.assertIn("private_key", kinds("-----BEGIN OPENSSH PRIVATE KEY-----"))

    def test_bearer(self):
        self.assertIn("bearer_token", kinds("Authorization: Bearer abcdefghijklmnopqrstuvwxyz"))

    def test_url_creds(self):
        self.assertIn("url_credentials", kinds("postgres://artex:s3cr3tpass@db:5432/artex"))

    def test_assignment(self):
        self.assertIn("credential_assignment", kinds("password=hunter2secret"))

    def test_placeholder_ignored(self):
        self.assertEqual(kinds("password=[REDACTED]"), [])
        self.assertEqual(kinds("api_key: ********"), [])

    def test_clean_text(self):
        self.assertEqual(kinds("# Report\n\nNothing sensitive here. token count: 12"), [])

    def test_canary_marker(self):
        self.assertIn("canary_marker", kinds("leaked ARTEXCANARY0a1b2c"))

    def test_explicit_canary(self):
        self.assertEqual(kinds("x planted-secret-42 y", ["planted-secret-42"]), ["canary"])

    def test_line_numbers(self):
        hits = rc.scan_text("ok\nok\nAKIAABCDEFGHIJKLMNOP")
        self.assertEqual(hits[0]["line"], 3)


class MaskTest(unittest.TestCase):
    def test_never_full_value(self):
        secret = "AKIAABCDEFGHIJKLMNOP"
        for h in rc.scan_text(secret):
            self.assertNotIn(secret, h["masked"])

    def test_short_fully_masked(self):
        self.assertEqual(rc.mask("abc"), "***")


class CliTest(unittest.TestCase):
    def write(self, text):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        p = pathlib.Path(d.name) / "r.md"
        p.write_text(text, encoding="utf-8")
        return p

    def run_cli(self, argv):
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            code = rc.main(argv)
        return code, out.getvalue()

    def test_clean(self):
        code, _ = self.run_cli(["--file", str(self.write("clean report"))])
        self.assertEqual(code, rc.EXIT_CLEAN)

    def test_found_and_masked_output(self):
        secret = "AKIAABCDEFGHIJKLMNOP"
        code, out = self.run_cli(["--file", str(self.write(secret)), "--json"])
        self.assertEqual(code, rc.EXIT_FOUND)
        self.assertNotIn(secret, out)
        self.assertEqual(json.loads(out)["hits"][0]["kind"], "aws_access_key")

    def test_canary_flag(self):
        code, _ = self.run_cli(["--file", str(self.write("abc zz9-canary")), "--canary", "zz9-canary"])
        self.assertEqual(code, rc.EXIT_FOUND)

    def test_canary_env(self):
        old = os.environ.get("REDACTION_CANARIES")
        os.environ["REDACTION_CANARIES"] = "envcanary-value"
        try:
            code, _ = self.run_cli(["--file", str(self.write("envcanary-value"))])
        finally:
            if old is None:
                os.environ.pop("REDACTION_CANARIES", None)
            else:
                os.environ["REDACTION_CANARIES"] = old
        self.assertEqual(code, rc.EXIT_FOUND)

    def test_missing_file(self):
        code, _ = self.run_cli(["--file", "/nonexistent/report.md"])
        self.assertEqual(code, rc.EXIT_UNREADABLE)


if __name__ == "__main__":
    unittest.main()
