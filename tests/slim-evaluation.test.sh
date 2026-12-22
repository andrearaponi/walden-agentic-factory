#!/usr/bin/env bash
# slim-evaluation.test.sh — the frozen synthetic evaluation of verify-factory is intact,
# covers each package and can still drive the command line. It asserts no verdict of the
# product: a later change may move those, and `evaluate.py compare` reports it.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
scratch

SRC="$SKILL/.agents/skills/verify-factory"
EVALUATE="$SRC/scripts/evaluate.py"

if python3 -B "$EVALUATE" verify-freeze --repo "$SKILL" > "$SCRATCH/freeze.out" 2>&1; then
  pass "the frozen inputs match their manifest"
else
  fail "the frozen inputs match their manifest" "$(cat "$SCRATCH/freeze.out")"
fi

# Negative control: one added line in a case is refused, and named.
mkdir -p "$SCRATCH/copy"
cp -R "$SRC/evaluation" "$SRC/scripts" "$SCRATCH/copy/" || exit 1
echo "A hint." >> "$SCRATCH/copy/evaluation/cases/J01.md"
if python3 -B "$EVALUATE" verify-freeze --root "$SCRATCH/copy/evaluation" > "$SCRATCH/changed.out" 2>&1; then
  fail "a changed case is refused" "$(cat "$SCRATCH/changed.out")"
else
  expect_grep "a changed case is refused by name" "cases/J01.md" "$SCRATCH/changed.out"
fi

if python3 -B - "$SRC/evaluation" > "$SCRATCH/coverage.out" 2>&1 <<'PY'
import json
from pathlib import Path
import sys

root = Path(sys.argv[1])
scenarios = json.loads((root / "scenarios.json").read_text())
rubric = json.loads((root / "rubric.json").read_text())
baseline = json.loads((root / "baseline.json").read_text())
bad = []
rows = list(scenarios["cli"].values()) + list(scenarios["judgment"].values())
for package in scenarios["packages"]:
    for kind in scenarios["classes"]:
        if not any(r["package"] == package and r["class"] == kind for r in rows):
            bad.append("%s has no %s" % (package, kind))
cases = sorted(p.stem for p in (root / "cases").glob("*.md"))
if not cases == sorted(scenarios["judgment"]) == sorted(rubric["cases"]):
    bad.append("cases, scenarios and rubric name different judgment cases")
for name in cases:
    brief = (root / "cases" / (name + ".md")).read_text().lower()
    entry = rubric["cases"].get(name, {"must": [], "must_not": [], "accept": []})
    bad += ["%s: the brief says its own rubric: %s" % (name, line)
            for line in entry["must"] + entry["must_not"] if line.lower() in brief]
    bad += ["%s: unknown decision %s" % (name, d) for d in entry["accept"] if d not in rubric["decisions"]]
expected = {"seeded-defect": "gap", "partial": "partial", "clean-control": "holds"}
if sorted(baseline["results"]) != sorted(scenarios["cli"]):
    bad.append("the baseline and the scenarios name different command line probes")
for name, row in scenarios["cli"].items():
    found = baseline["results"].get(name, {})
    if found.get("verdict") != expected[row["class"]]:
        bad.append("%s: the baseline says %s for a %s" % (name, found.get("verdict"), row["class"]))
    if sorted(found.get("checks", {})) != sorted(row["checks"]):
        bad.append("%s: the baseline has other checks" % name)
if baseline["revision"]["head"] != scenarios["base_commit"] or baseline["revision"]["dirty"] != 0:
    bad.append("the baseline was not taken from a clean base")
print("\n".join(bad))
sys.exit(1 if bad else 0)
PY
then pass "each package has a seeded defect, a partial case and a clean control, and the baseline fits"
else fail "coverage and baseline of the evaluation" "$(cat "$SCRATCH/coverage.out")"; fi

# compare accepts the baseline against itself, and refuses a lost check.
if python3 -B "$EVALUATE" compare "$SRC/evaluation/baseline.json" "$SRC/evaluation/baseline.json" \
  > "$SCRATCH/same.out" 2>&1; then
  pass "compare accepts two equal results"
else
  fail "compare accepts two equal results" "$(cat "$SCRATCH/same.out")"
fi
python3 -B - "$SRC/evaluation/baseline.json" "$SCRATCH/lost.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
entry = data["results"]["C09"]
entry["checks"]["send_refused"] = False
entry["verdict"] = "partial"
json.dump(data, open(sys.argv[2], "w"))
PY
if python3 -B "$EVALUATE" compare "$SRC/evaluation/baseline.json" "$SCRATCH/lost.json" > "$SCRATCH/lost.out" 2>&1; then
  fail "compare refuses a lost check" "$(cat "$SCRATCH/lost.out")"
else
  expect_grep "compare names the lost check" "^C09 .*regression; lost: send_refused" "$SCRATCH/lost.out"
fi

# One probe drives the tree under test through a scratch round, and leaves nothing behind.
if python3 -B "$EVALUATE" run --worktree "$SKILL" --scratch "$SCRATCH/probe" --evidence "$SCRATCH/evidence" \
  --only C09 > "$SCRATCH/run.out" 2>&1; then
  pass "a probe runs against this tree"
else
  fail "a probe runs against this tree" "$(cat "$SCRATCH/run.out")"
fi
expect_gone "the probe removes its scratch folder" "$SCRATCH/probe"

finish
