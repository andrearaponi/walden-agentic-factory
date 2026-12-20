"""Offline unit checks for benchmark bookkeeping; integration uses the real CLI."""
import argparse
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

SPEC = importlib.util.spec_from_file_location("benchmark", Path(__file__).with_name("benchmark.py"))
benchmark = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(benchmark)


class BenchmarkTests(unittest.TestCase):
    def fixture(self, path, *, label="baseline", digest="fixed", outcome="pass", seconds=1):
        path.mkdir()
        benchmark.write_json(path / "run.json", dict(label=label, workload_sha256=digest, outcome=outcome))
        benchmark.write_json(path / "workload.json", dict(workload_sha256=digest,
                             measured_seconds=seconds, commands=48, stdout_bytes=100))
        return path

    def test_rpc_counts_processes_not_requests(self):
        rows = [dict(pid=1, method="hello"), dict(pid=1, method="terminal.get"),
                dict(pid=2, method="hello"), dict(pid=1, method="terminal.get")]
        self.assertEqual(benchmark.rpc_summary(rows), dict(connector_processes=2, hello_calls=2,
                         methods={"hello": 2, "terminal.get": 2}))
        self.assertEqual(benchmark.rpc_summary([])["connector_processes"], 0)

    def test_summary_range_median_and_separate_labels(self):
        with tempfile.TemporaryDirectory() as root:
            root = Path(root)
            paths = [self.fixture(root / str(i), seconds=value) for i, value in enumerate((3, 1, 2))]
            paths.append(self.fixture(root / "candidate", label="candidate", seconds=4))
            summary = benchmark.summarize(paths)
            self.assertEqual(summary["groups"]["baseline"]["measured_seconds"],
                             dict(min=1, median=2, max=3))
            self.assertEqual(summary["groups"]["candidate"]["runs"], 1)

    def test_summary_refuses_failed_or_changed_workloads(self):
        with tempfile.TemporaryDirectory() as root:
            root = Path(root)
            a = self.fixture(root / "a")
            b = self.fixture(root / "b", digest="changed")
            with self.assertRaisesRegex(ValueError, "hashes differ"):
                benchmark.summarize([a, b])
            c = self.fixture(root / "c", outcome="failed")
            with self.assertRaisesRegex(ValueError, "failed run"):
                benchmark.summarize([a, c])

    def test_fingerprint_binds_every_input(self):
        original = benchmark.workload_digest()
        self.assertEqual(len(original), 64)
        with tempfile.TemporaryDirectory() as root:
            root = Path(root)
            names = ("benchmark.py", "benchmark-drive.sh", "verify-factory.sh", "fake-hc.py",
                     "fixtures/benchmark-pi.jsonl", "fixtures/benchmark-claude.jsonl")
            for name in names:
                target = root / name
                target.parent.mkdir(exist_ok=True)
                target.write_bytes((benchmark.HERE / name).read_bytes())
            with patch.object(benchmark, "HERE", root):
                self.assertEqual(benchmark.workload_digest(), original)
                for name in names:
                    path = root / name
                    data = path.read_bytes()
                    path.write_bytes(data + b"\n")
                    self.assertNotEqual(benchmark.workload_digest(), original, name)
                    path.write_bytes(data)

    def test_run_never_overwrites_evidence_or_launches_on_overlap(self):
        with tempfile.TemporaryDirectory() as root:
            root = Path(root)
            evidence = root / "kept"
            evidence.mkdir()
            (evidence / "proof").write_text("keep")
            args = argparse.Namespace(evidence=evidence, scratch=root / "scratch", worktree=root,
                                      label="test", prefix="test01")
            with patch.object(benchmark.subprocess, "run") as launch:
                with self.assertRaises(FileExistsError):
                    benchmark.run(args)
                launch.assert_not_called()
            self.assertEqual((evidence / "proof").read_text(), "keep")
            args.evidence = root / "new"
            args.scratch = args.evidence / "nested"
            with patch.object(benchmark.subprocess, "run") as launch:
                with self.assertRaisesRegex(ValueError, "disjoint"):
                    benchmark.run(args)
                launch.assert_not_called()

    def test_fixtures_are_synthetic_valid_jsonl_for_both_clis(self):
        for cli in ("pi", "claude"):
            path = benchmark.HERE / f"fixtures/benchmark-{cli}.jsonl"
            rows = [json.loads(line) for line in path.read_text().splitlines()]
            self.assertGreaterEqual(len(rows), 3)
            self.assertIn("synthetic", path.read_text())


if __name__ == "__main__":
    unittest.main()
