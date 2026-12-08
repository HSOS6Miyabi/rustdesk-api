import csv
import importlib.util
import json
import tempfile
import unittest
from pathlib import Path

SPEC = importlib.util.spec_from_file_location(
    "report_go_coverage", Path(__file__).resolve().parents[1] / "scripts/report_go_coverage.py")
coverage = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(coverage)


class CoverageReportTests(unittest.TestCase):
    def test_duplicate_blocks_are_counted_once_and_missing_files_are_explicit(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "go.mod").write_text("module example.test/app\n")
            (root / "a.go").touch()
            (root / "b.go").touch()
            (root / "windows.go").touch()
            (root / "a_test.go").touch()
            profile = root / "coverage.out"
            profile.write_text(
                "mode: atomic\n"
                "example.test/app/a.go:1.1,2.3 2 0\n"
                "example.test/app/a.go:1.1,2.3 2 1\n"
                "example.test/app/a.go:3.1,4.3 3 0\n"
                "example.test/app/b.go:1.1,1.8 1 1\n"
            )
            output = root / "report"
            summary = coverage.report(root, profile, output)
            self.assertEqual((summary["covered"], summary["statements"]), (3, 6))
            self.assertEqual(summary["coverage_percent"], 50)
            self.assertEqual(summary["files_not_in_profile"], ["windows.go"])
            self.assertEqual(summary["fully_covered_files"], 1)
            self.assertEqual(json.loads((output / "summary.json").read_text()), summary)
            with (output / "uncovered-blocks.csv").open(newline="") as file:
                blocks = list(csv.DictReader(file))
            self.assertEqual(len(blocks), 1)
            self.assertEqual((blocks[0]["file"], blocks[0]["start_line"], blocks[0]["statements"]),
                             ("a.go", "3", "3"))
            with (output / "files.csv").open(newline="") as file:
                rows = list(csv.DictReader(file))
            self.assertEqual(rows[-1]["status"], "not_in_profile")

    def test_conflicting_block_counts_and_malformed_input_are_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            profile = Path(tmp) / "coverage.out"
            for content in (
                "invalid\n",
                "mode: atomic\ninvalid\n",
                "mode: atomic\na.go:1.1,1.5 1 1\na.go:1.1,1.5 2 0\n",
            ):
                profile.write_text(content)
                with self.assertRaises(ValueError):
                    coverage.read_blocks(profile, "example.test/app")


if __name__ == "__main__":
    unittest.main()
