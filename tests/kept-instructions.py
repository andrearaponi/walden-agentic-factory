"""The statements about a kept worker and a window, each in its file.

lint.sh runs this on the tree under test; its control test runs it on changed
copies. It proves that the statements are there, not that a reader succeeds
with them.

usage: kept-instructions.py <root of the tree>
"""
import glob
import os
import re
import sys

ROLE = "assets/factory/roles/orchestrator.md"
RUNNING = "references/running.md"
PLAN = "assets/factory/PLAN.md"
PREPARED = "`bin/factory agents commands <name>`"

REQUIRED = {
    ROLE: [
        "Never follow an assignment with another prompt, except the one prompt after a worker's return",
        "for a prompt that was not sent or a closing command that was refused.",
        "For `?` or `unknown`, first read the cause under the list",
        "- **`kept`**",
        "Assign that worker nothing new and release nothing.",
        "Ask the operator one question with the local reference to the release, " + PREPARED,
        "pass on the path it prints, never the content",
        "blocking when an open item needs the worker.",
        "**A worker that could not be verified:** look at `bin/factory agents list` again.",
        "If it lasts, ask in the same way, with the same reference",
        "**After the return,**",
        "Only if it is `idle` or `done`, still holds its open step and no delivery is uncertain, send one prompt",
        "Otherwise send nothing",
        "A launch that was never ready gets none.",
        "the warning of the command that sent it says so",
        "and if the screen does not settle it, send nothing: the stall limit reports the agent",
        "or an agent is blocked, in error, kept, gone, or free with its step open.",
    ],
    RUNNING: [
        "a kept orchestrator, an orchestrator that is free with no wait running",
        "For `?`, first read what `bin/factory agents list` says of the worker",
        "To type, the operator asks for the same watch file and runs its command without `--observe`; an agent never does.",
        "Send no second work prompt, except the one prompt after a worker's return, "
        "for a prompt that was not sent or a closing command that was refused",
        "## 13. Workers in a window, and the way back to work",
        "a round runs the same without the Herdr window, an observer or the dashboard.",
        "One observer pane for each worker that you want to watch.",
        "The dashboard has a place of its own",
        "a terminal that is neither a worker's nor an observer's.",
        "Pass on the path, not the content.",
        "| Give the worker's terminal a pane |",
        "| The keep button of a peek |",
        "| Label its terminal for a space (`herdr.space`) |",
        "| Type through an interactive view |",
        "| The change of size that an interactive view causes |",
        "| Close the worker's pane, or the tab or space that contains it | Ends the worker |",
        "A release does not bring it back.",
        "The way back is `bin/factory agents remove <name>`, then `bin/factory agents add <name>`",
        "`hc keep <address> --off`. The factory prepares the full command",
        "`herdr-app do terminal.park --terminal <address in that window>`",
        "is not documented, and the app could set keep again.",
        "A **replaced** worker has another program",
        "then `hc kill`, then `hc rm`.",
        "For a **lost** or **unverified** worker",
        "`agents list` shows `NAME TAKEN`",
        "`bin/factory agents commands <name> --old <address>`",
        "Answer the question as soon as the operator decides",
        "A kept or unverified orchestrator can ask nothing",
        "send one prompt: `bin/factory agents send orchestrator --text",
    ],
    "SKILL.md": [
        "`read`, `commands`)",
        "`hc attach --observe`",
        PREPARED,
        "Answer the question as soon as the operator decides",
        "prompt it once after its return",
        "and at once for any other decision",
    ],
    "README.md": ["`hc attach --observe`", PREPARED],
    PLAN: ["`hc attach --observe`", PREPARED, "passes on the path it prints, not the content."],
}

# A command for one Core, or the advice that this text replaces.
ATTACH = re.compile(r"hc attach\s+(?:--observe\s+)?(?:<[^>`]*>|(?:[\w.-]+/)?t[0-9]+\b)")
GONE = [
    "For `?`, check Core availability, not the worker.",
    "The operator can dismiss the panel by attaching to the verified address.",
]


def main(root):
    def read(path):
        with open(os.path.join(root, path), encoding="utf-8") as handle:
            # A sentence that a line break splits is the same sentence.
            return " ".join(handle.read().split())

    bad = []
    for path, phrases in REQUIRED.items():
        # An installed skill has no README.
        if path == "README.md" and not os.path.isfile(os.path.join(root, path)):
            continue
        text = read(path)
        bad.extend("%s: missing: %s" % (path, phrase) for phrase in phrases if phrase not in text)

    paths = ["SKILL.md", "README.md"]
    for pattern in ("references/*.md", "assets/factory/**/*.md"):
        found = glob.glob(os.path.join(glob.escape(root), pattern), recursive=True)
        paths.extend(sorted(os.path.relpath(p, root) for p in found))
    for path in paths:
        if not os.path.isfile(os.path.join(root, path)):
            continue
        text = read(path)
        bad.extend("%s: a bare command: %s" % (path, m.group(0)) for m in ATTACH.finditer(text))
        bad.extend("%s: the old advice: %s" % (path, words) for words in GONE if words in text)

    for line in bad:
        print(line)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1]))
