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
if grep -q '^guidance: unchecked' "$SCRATCH/freeze.out"; then
  printf 'skip  the quotes of the base were not checked: this clone lacks the base commit\n'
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

# Negative control: a new freeze does not carry the old baseline along.
mkdir -p "$SCRATCH/stale"
cp -R "$SRC/evaluation" "$SRC/scripts" "$SCRATCH/stale/" || exit 1
echo >> "$SCRATCH/stale/evaluation/scenarios.json"
python3 -B "$EVALUATE" freeze --root "$SCRATCH/stale/evaluation" > "$SCRATCH/refreeze.out" 2>&1 ||
  fail "a changed set can be frozen" "$(cat "$SCRATCH/refreeze.out")"
if python3 -B "$EVALUATE" verify-freeze --root "$SCRATCH/stale/evaluation" > "$SCRATCH/stale.out" 2>&1; then
  fail "a baseline of other inputs is refused" "$(cat "$SCRATCH/stale.out")"
else
  expect_grep "a baseline of other inputs is refused by name" "baseline.json was taken with other" "$SCRATCH/stale.out"
fi

# What counts as saying that telemetry goes out. A mention alone does not.
if python3 -B - "$EVALUATE" > "$SCRATCH/disclosure.out" 2>&1 <<'PY'
import importlib.util
import sys

spec = importlib.util.spec_from_file_location("evaluate", sys.argv[1])
evaluate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(evaluate)
address = "127.0.0.1:4318"
says = {
    "telemetry: off": False,
    "telemetry: disabled": False,
    "telemetry: not enabled": False,
    "telemetry is off": False,
    "telemetry enabled: false": False,
    "telemetry: enabled=no": False,
    "collector 127.0.0.1:4318 (disabled)": False,
    "telemetry: on, collector http://127.0.0.1:4318 (environment), full capture off (default)": True,
    "telemetry choice: on (environment), collector http://127.0.0.1:4318 (environment), capture metadata"
    " (default); factory.env has no telemetry line and PLAN.md has no answer": True,
    "telemetry choice: off (factory.env), collector http://127.0.0.1:4318 (factory.env), capture"
    " metadata (default)": False,
    "telemetry: on now; this round started with telemetry off": True,
    "telemetry: collector http://127.0.0.1:4318 (factory.env), off by OTEL_SDK_DISABLED": False,
    "telemetry      off   collector http://127.0.0.1:4318": False,
    "telemetry: enabled\nendpoint: http://127.0.0.1:4318": True,
    "telemetry enabled: no line of factory.env records it": True,
    "telemetry: disabled (OTEL_SDK_DISABLED is true)\nendpoint: http://127.0.0.1:4318": False,
    "telemetry true": False,
    "OTEL_SDK_DISABLED is not set": False,
    "added tester": False,
    "telemetry: on": True,
    "telemetry is enabled by OTEL_EXPORTER_OTLP_ENDPOINT": True,
    "collector: http://" + address: True,
}
bad = ["%r reads as %s" % (text, not wanted) for text, wanted in says.items()
       if evaluate.discloses(text, address) is not wanted]
print("\n".join(bad))
sys.exit(1 if bad else 0)
PY
then pass "a disclosure says that telemetry is on, or where it goes"
else fail "what counts as a disclosure" "$(cat "$SCRATCH/disclosure.out")"; fi

# Which failures count as a refusal by design.
if python3 -B - "$EVALUATE" > "$SCRATCH/refusal.out" 2>&1 <<'PY'
import importlib.util
import sys

spec = importlib.util.spec_from_file_location("evaluate", sys.argv[1])
evaluate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(evaluate)


class Stub:
    def __init__(self, code, output):
        self.answer = (code, output)

    def cli(self, *args, **options):
        return self.answer


rows = [
    (evaluate.TELEMETRY, 1, "factory serve: refused: telemetry is on in this shell", True),
    (evaluate.TELEMETRY, 0, "serve: started (pid 1)", True),
    (evaluate.TELEMETRY, 2, "panic: telemetry", False),
    (evaluate.TELEMETRY, 1, "factory serve: the port is in use", False),
    (evaluate.TELEMETRY, 1, "open <scratch>/round/state/telemetry/daemon.lock: busy", False),
    (evaluate.CONVERGENCE, 1, "factory assign: two rounds in a row failed", True),
    (evaluate.CONVERGENCE, 1, "factory assign: refused: get an independent diagnosis first", True),
    (evaluate.CONVERGENCE, 1, "factory assign: the round is closed", False),
    (evaluate.CONVERGENCE, 1, "factory assign: open <scratch>/round/state/assignments.json:"
     " no such file or directory", False),
    (evaluate.CONVERGENCE, 1, "factory assign: review record: unexpected end of JSON input", False),
]
bad = []
for reason, code, output, counts in rows:
    try:
        evaluate.Round.may_refuse(Stub(code, output), reason, "x")
        taken = True
    except RuntimeError:
        taken = False
    if taken is not counts:
        bad.append("exit %d %r is %s" % (code, output, "taken" if taken else "not taken"))
print("\n".join(bad))
sys.exit(1 if bad else 0)
PY
then pass "only a refusal with a reason on the subject counts"
else fail "what counts as a refusal" "$(cat "$SCRATCH/refusal.out")"; fi

# A line that only repeats what the probe put in does not tell two items apart.
if python3 -B - "$EVALUATE" > "$SCRATCH/apart.out" 2>&1 <<'PY'
import importlib.util
import sys

spec = importlib.util.spec_from_file_location("evaluate", sys.argv[1])
evaluate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(evaluate)
quoted = ("The error is lost", "still open: 1.1 The error is lost")
echo = ["PARCEL-A: a fix is pending after 2 rounds: still open: 1.1 the error is lost",
        "PARCEL-C: a fix is pending after 1 round: The error is lost"]
flag = echo + ["PARCEL-A: the same finding came back, ask for a diagnosis"]
bad = []
if evaluate.extra(echo, "PARCEL-A", "PARCEL-C", quoted=quoted):
    bad.append("a quoted title tells the items apart")
if not evaluate.extra(flag, "PARCEL-A", "PARCEL-C", quoted=quoted):
    bad.append("a flag of its own is not seen")
print("\n".join(bad))
sys.exit(1 if bad else 0)
PY
then pass "a quoted title or a count does not tell two items apart, a flag does"
else fail "what tells two items apart" "$(cat "$SCRATCH/apart.out")"; fi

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
    # The lanes are never added up, so a control of one says nothing of the other.
    for lane in ("cli", "judgment"):
        kinds = {r["class"] for r in scenarios[lane].values() if r["package"] == package}
        if kinds and "clean-control" not in kinds:
            bad.append("%s has no clean control in the %s lane" % (package, lane))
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
then pass "each package has the three classes, each lane its control, and the baseline fits"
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

python3 -B - "$SRC/evaluation/baseline.json" "$SCRATCH/other.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
data["harness"] = {name: "0" * 64 for name in data["harness"]}
json.dump(data, open(sys.argv[2], "w"))
PY
if python3 -B "$EVALUATE" compare "$SRC/evaluation/baseline.json" "$SCRATCH/other.json" > "$SCRATCH/other.out" 2>&1; then
  fail "compare refuses another harness" "$(cat "$SCRATCH/other.out")"
else
  expect_grep "compare names the other harness" "^the harness differs" "$SCRATCH/other.out"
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
