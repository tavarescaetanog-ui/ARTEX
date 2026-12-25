#!/usr/bin/env python3
# workers/tests/test_toolrag_projection.py
"""Contrato da projeção vista pelo worker: core presente, cap respeitado, sem duplicata."""
import json
import pathlib
import unittest

FIXTURE = pathlib.Path(__file__).parent / "testdata" / "projection_sample.json"


class ProjectionContract(unittest.TestCase):
    def setUp(self):
        self.p = json.loads(FIXTURE.read_text(encoding="utf-8"))
        self.cap = self.p["max_chars"]
        self.topk = self.p["topk"]

    def test_core_sempre_presente(self):
        for core in self.p["core"]:
            self.assertIn(core, self.p["chosen"], f"core ausente: {core}")

    def test_chars_bate_com_sizes(self):
        self.assertEqual(self.p["chars"], sum(self.p["sizes"].values()))

    def test_caps_batem_com_lista(self):
        self.assertEqual(self.p["topk"], 4)
        self.assertEqual(self.p["max_chars"], 1500)

    def test_cap_de_topk(self):
        self.assertLessEqual(len(self.p["chosen"]), self.topk)

    def test_cap_de_caracteres(self):
        self.assertLessEqual(sum(self.p["sizes"].values()), self.cap)

    def test_sem_duplicata(self):
        self.assertEqual(len(self.p["chosen"]), len(set(self.p["chosen"])))

    def test_so_do_catalogo(self):
        catalog = set(self.p["sizes"]) | set(self.p["dropped"])
        for name in self.p["chosen"]:
            self.assertIn(name, catalog)

    def test_fallback_declarado(self):
        self.assertIn(self.p["fallback"], ("", "no_embedding", "embedding_error"))


if __name__ == "__main__":
    unittest.main()
