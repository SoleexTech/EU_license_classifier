"""Regression cases for patch releases and successive wheel previews."""
import unittest

from packaging.version import Version

from check_preview_wheel import check_versions


class PreviewVersions(unittest.TestCase):
    def test_release_transition(self):
        history = ["0.1.0.dev4", "0.1.1.dev5", "0.1.1.dev6"]
        for stable in ("0.1.0", "0.1.1"):
            with self.subTest(stable=stable):
                self.assertEqual(check_versions(history, Version(stable)), Version("0.1.1.dev6"))
        history.append("0.1.2.dev7")
        self.assertEqual(check_versions(history, Version("0.1.1")), Version("0.1.2.dev7"))

    def test_invalid_transitions(self):
        for bad in ("0.1.1.dev6", "0.1.1.dev5", "0.1.2.dev1", "0.1.3.dev7", "0.1.2"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                check_versions(["0.1.1.dev6", bad], Version("0.1.1"))


if __name__ == "__main__":
    unittest.main()
