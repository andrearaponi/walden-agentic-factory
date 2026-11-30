#!/usr/bin/env python3
"""factory-adopt.py — what a round has of its product, taken into the factory of the product.

  factory-adopt.py <skill> <factory-dir> <product-dir> --new [--take <path>]...
  factory-adopt.py <skill> <factory-dir> <product-dir> --take <path> [--take <path>]...

factory-init.sh calls it, for --new-product <product-dir> --from <factory-dir> and for
--take. It reads the factory folder of a round and never changes it.

A round fills its files: the path of its folder, its name, the prefix of its agents. In the
factory of a product those are placeholders again, {{FACTORY}}, {{NAME}} and {{PREFIX}},
which the next round fills with its own. A line that the round left as the template had it
goes back to the template's line. In the other lines the path of the folder and the names
of the agents are put back; the home of whoever ran the round becomes ~ in a Markdown
file, and is counted in every other file, where ~ would not work.

--new takes the plan, with the goal and the queue of the template again, the team,
factory.env when the round set more than its name, and the files that the round has and
the skill has not: hooks, checks, documents, skills, roles, scripts. It lists what only a
person can decide. A file of the round that the plan names, in board/ or in tmp/, may be a
document that lasts or the record of one round. A template that the round has otherwise
than the skill is a change of the product or the skill's own change since the round was
made, and nothing in the folder says which.

--take takes one file by its path in the folder. A file that has a template is recorded as
taken from the template of now: what the skill changes later is merged into it by
factory-init.sh --update-product.

Exit status: 0 done, 1 refused and nothing written, 2 a wrong argument.
"""
import difflib
import os
import re
import shlex
import shutil
import sys

TEXT_LIMIT = 256 * 1024  # a larger file is not read as text, and not taken by itself
OWN = ("hooks", "checks", "docs", "skills", "roles", "bin")  # where a round keeps what is its own
RECORDS = ("RETRO.md", os.path.join("board", "STATUS.md"))  # of one round: bin/close.sh keeps them
NEVER = ("wt", "state")  # the repositories of the round, and what its scripts remember
PRIVATE_KEY = re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----")


def fail(message, status=1):
    print("factory-adopt: " + message, file=sys.stderr)
    sys.exit(status)


def text_of(path):
    """The text of a file, or None when it is not UTF-8 text or is too large to be one."""
    try:
        with open(path, "rb") as handle:
            data = handle.read(TEXT_LIMIT + 1)
    except OSError:
        return None
    if len(data) > TEXT_LIMIT or b"\0" in data:
        return None
    try:
        return data.decode("utf-8")
    except UnicodeDecodeError:
        return None


class Round:
    """The factory folder of a round, and what it filled its files with."""

    def __init__(self, skill, source):
        self.skill, self.source = skill, source
        self.templates = os.path.join(skill, "assets", "factory")
        env = {}
        for line in (text_of(os.path.join(source, "factory.env")) or "").splitlines():
            match = re.match(r"^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$", line)
            if match:
                try:
                    parts = shlex.split(match.group(2), comments=True)
                except ValueError:
                    parts = []
                env[match.group(1)] = parts[0] if parts else ""
        self.prefix, self.name = env.get("AGENT_PREFIX", ""), env.get("ROUND", "")
        plan = text_of(os.path.join(source, "PLAN.md")) or ""
        # The folder may have been moved since: its plan has the path that it was made with.
        folders = {source, os.path.realpath(source)}
        made_as = re.search(r"(?m)^Factory folder: `([^`\n]+)`", plan)
        if made_as and os.path.isabs(made_as.group(1)):
            folders.add(made_as.group(1).rstrip("/"))
        self.folders = sorted(folders, key=len, reverse=True)
        self.home = (os.environ.get("HOME") or "").rstrip("/")
        # The names of its agents: those of the templates, those of its team, and its assistant.
        words = {"assistant"}
        for where, _, files in os.walk(self.templates):
            for file in files:
                words.update(re.findall(r"\{\{PREFIX\}\}([a-z][a-z0-9_-]*)", text_of(os.path.join(where, file)) or ""))
        for line in (text_of(os.path.join(source, "team.tsv")) or "").splitlines():
            row = line[5:] if line.startswith("#off ") else line
            name = row.split("\t")[0].strip()
            if row.strip() and not row.startswith("#") and self.prefix and name.startswith(self.prefix):
                words.add(name[len(self.prefix):])
        names = sorted((self.prefix + word for word in words if word), key=len, reverse=True) if self.prefix else []
        self.agents = re.compile(r"(?<![A-Za-z0-9_-])(?:%s)(?![A-Za-z0-9_-])" % "|".join(map(re.escape, names))) if names else None

    def template(self, rel):
        path = os.path.join(self.templates, rel)
        return text_of(path) if os.path.isfile(path) else None

    def is_script_of_the_skill(self, rel):
        return os.path.dirname(rel) == "bin" and os.path.exists(os.path.join(self.skill, "scripts", os.path.basename(rel)))

    def unfilled(self, text, template=None, markdown=False):
        """(text, homes): the text with its placeholders back, and how many times it named the home."""
        known = {}
        for raw in (template or "").split("\n"):
            if "{{" in raw:
                for folder in self.folders:
                    known[raw.replace("{{FACTORY}}", folder).replace("{{NAME}}", self.name).replace("{{PREFIX}}", self.prefix)] = raw
        out, homes = [], 0
        for line in text.split("\n"):
            if line in known:
                out.append(known[line])
                continue
            for folder in self.folders:
                line = line.replace(folder, "{{FACTORY}}")
            if self.agents:
                line = self.agents.sub(lambda match: "{{PREFIX}}" + match.group(0)[len(self.prefix):], line)
            if self.home and self.home in line:
                homes += line.count(self.home)
                if markdown:
                    line = line.replace(self.home, "~")
            out.append(line)
        return "\n".join(out), homes


def sections(text):
    """The parts of a Markdown text, each from its '## ' heading: [(heading or None, part)]."""
    out = []
    for part in re.split(r"(?m)^(?=## )", text):
        match = re.match(r"## (.+?)\s*\n", part)
        out.append((match.group(1) if match else None, part))
    return out


def plan_of_the_product(round_, text):
    """The plan of a round as the plan of its product: the title, the goal and the queue are
    the template's again. Returns (text, homes, the headings that the template does not have)."""
    template = round_.template("PLAN.md") or ""
    text, homes = round_.unfilled(text, template, markdown=True)
    fresh = dict(sections(template))
    parts = []
    for heading, part in sections(text):
        parts.append(fresh[heading] if heading in ("Goal", "Queue") and heading in fresh else part)
    if template and parts:
        parts[0] = re.sub(r"\A# [^\n]*", lambda _: template.split("\n", 1)[0], parts[0], count=1)
    extra = [heading for heading, _ in sections(text) if heading and heading not in fresh]
    return "".join(parts), homes, extra


def env_of_the_product(round_, text):
    """factory.env of a round as that of its product: its name and its prefix are the round's,
    so those lines are the template's again. Returns (text, homes)."""
    template = round_.template("factory.env") or ""
    lines = []
    for line in text.split("\n"):
        match = re.match(r"^(ROUND|TAB_LABEL|AGENT_PREFIX)=", line)
        if match:
            line = next((raw for raw in template.split("\n") if raw.startswith(match.group(1) + "=")), line)
        lines.append(line)
    return round_.unfilled("\n".join(lines), template)


def team_of_the_product(round_, text):
    """team.tsv of a round as that of its product: the name of each agent starts with the
    placeholder of the prefix, also when the round had none. Returns (text, homes)."""
    text, homes = round_.unfilled(text, round_.template("team.tsv"))
    lines = []
    for line in text.split("\n"):
        off = "#off " if line.startswith("#off ") else ""
        row = line[len(off):]
        if row.strip() and not row.startswith("#") and "\t" in row and not row.startswith("{{PREFIX}}"):
            name, rest = row.split("\t", 1)
            if not round_.prefix:
                row = "{{PREFIX}}" + name + "\t" + rest
        lines.append(off + row)
    return "\n".join(lines), homes


class Adoption:
    """What is going to be written in the product: nothing is, until all of it is known."""

    def __init__(self, round_, product):
        self.round, self.product = round_, product
        self.files = {}  # rel -> (text or None, the path to copy bytes and mode from)
        self.homes = {}  # rel -> how many times it names the home
        self.rewritten = set()  # the Markdown files where the home became ~
        self.extra_sections = []  # the headings of the plan that the template does not have

    def refusal(self, rel):
        """Why a file of the folder is not taken, or None."""
        source = self.round.source
        path = os.path.join(source, rel)
        if os.path.isabs(rel) or rel.split(os.sep)[0] == ".." or (os.sep + ".." + os.sep) in (os.sep + rel + os.sep):
            return "it is not a path inside the folder of the round"
        if not os.path.isfile(path) or os.path.islink(path):
            return "it is not a file of the folder of the round"
        if rel.split(os.sep)[0] in NEVER:
            return "wt/ has the repositories of the round, and state/ what its scripts remember: neither is of the product"
        if rel in RECORDS:
            return "it is the record of one round: bin/close.sh keeps it in rounds/ of the product"
        if self.round.is_script_of_the_skill(rel):
            return "it is a script of the skill, which a product does not replace"
        if os.path.exists(os.path.join(self.product, "factory", rel)) or rel in self.files:
            return "the product already has factory/%s: bring the change there by hand" % rel
        text = text_of(path)
        if text is not None and PRIVATE_KEY.search(text):
            return "it holds a private key, which never goes in the factory of a product"
        return None

    def take(self, rel):
        """Decide what the product gets for a file of the folder. Returns False when it is the
        same as the template of the skill, so that there is nothing to take."""
        path = os.path.join(self.round.source, rel)
        text = text_of(path)
        template = self.round.template(rel)
        homes = 0
        if text is None:
            self.files[rel] = (None, path)
            return True
        if rel == "PLAN.md":
            text, homes, self.extra_sections = plan_of_the_product(self.round, text)
            self.rewritten.add(rel)
        elif rel == "factory.env":
            text, homes = env_of_the_product(self.round, text)
        elif rel == "team.tsv":
            text, homes = team_of_the_product(self.round, text)
        else:
            markdown = rel.endswith(".md")
            text, homes = self.round.unfilled(text, template, markdown)
            if markdown:
                self.rewritten.add(rel)
        if template is not None and text == template and rel not in ("PLAN.md", "team.tsv"):
            return False
        self.files[rel] = (text, path)
        if homes:
            self.homes[rel] = homes
        return True

    def write(self):
        for rel, (text, path) in sorted(self.files.items()):
            target = os.path.join(self.product, "factory", rel)
            os.makedirs(os.path.dirname(target), exist_ok=True)
            if text is None:
                shutil.copyfile(path, target)
            else:
                with open(target, "w", encoding="utf-8") as handle:
                    handle.write(text)
            if os.access(path, os.X_OK):
                os.chmod(target, os.stat(target).st_mode | 0o111)
            # What the skill changes in the template later is merged from here.
            template = os.path.join(self.round.templates, rel)
            if os.path.isfile(template):
                base = os.path.join(self.product, ".skeleton", rel)
                os.makedirs(os.path.dirname(base), exist_ok=True)
                shutil.copyfile(template, base)


def listed(files):
    """Files as a line of a report: one by one when they are few, by folder when they are many."""
    if len(files) <= 8:
        return ", ".join(files)
    alone = [rel for rel in files if os.sep not in rel]
    folders = {}
    for rel in files:
        if os.sep in rel:
            parts = rel.split(os.sep)
            folders.setdefault(os.sep.join(parts[:2]) if len(parts) > 2 else parts[0], []).append(rel)
    out = list(alone)
    for folder, inside in sorted(folders.items()):
        out.append(inside[0] if len(inside) == 1 else "%s/ (%d files)" % (folder, len(inside)))
    return ", ".join(out)


def own_files(round_):
    """The files that the round has in the folders of its own and the skill has not."""
    out = []
    for folder in OWN:
        for where, folders, files in os.walk(os.path.join(round_.source, folder)):
            folders[:] = sorted(name for name in folders if name != "__pycache__" and not name.startswith("."))
            for file in sorted(files):
                rel = os.path.relpath(os.path.join(where, file), round_.source)
                if file.startswith(".") or os.path.islink(os.path.join(where, file)):
                    continue
                if os.path.isfile(os.path.join(round_.templates, rel)) or round_.is_script_of_the_skill(rel):
                    continue
                if folder == "bin" and os.path.dirname(rel) != "bin":
                    continue
                out.append(rel)
    return out


def named_by(round_, plan):
    """(inside, outside): the files of the folder that the plan of the product names by their
    path, and the files of this machine outside the folder that it names."""
    inside, outside = [], []
    names = re.findall(r"\{\{FACTORY\}\}/([A-Za-z0-9._/-]+)", plan)
    names += re.findall(r"(?<![A-Za-z0-9._/{}~-])((?:board|docs|hooks|checks|skills|roles|tools|tmp|bin)/[A-Za-z0-9._/-]+)", plan)
    for name in names:
        rel = os.path.normpath(name.rstrip(".,:;"))
        if rel not in inside and os.path.isfile(os.path.join(round_.source, rel)):
            inside.append(rel)
    for name in re.findall(r"(?<![A-Za-z0-9._/{}-])(~/[A-Za-z0-9._/-]+)", plan):
        path = os.path.expanduser(name.rstrip(".,:;"))
        if os.path.isfile(path) and name.rstrip(".,:;") not in outside:
            outside.append(name.rstrip(".,:;"))
    return inside, outside


def differing(round_, skip):
    """The templates that the round has otherwise than the skill: [(rel, added, removed)]."""
    out = []
    for where, _, files in sorted(os.walk(round_.templates)):
        for file in sorted(files):
            rel = os.path.relpath(os.path.join(where, file), round_.templates)
            mine = os.path.join(round_.source, rel)
            if rel in skip or rel in RECORDS or not os.path.isfile(mine):
                continue
            template, text = round_.template(rel), text_of(mine)
            if template is None or text is None:
                continue
            text, _ = round_.unfilled(text, template, rel.endswith(".md"))
            if text == template:
                continue
            added = removed = 0
            for line in difflib.unified_diff(template.split("\n"), text.split("\n"), lineterm="", n=0):
                added += line.startswith("+") and not line.startswith("+++")
                removed += line.startswith("-") and not line.startswith("---")
            out.append((rel, added, removed))
    return out


def main():
    args = sys.argv[1:]
    # An empty name would be read as the folder that this runs in.
    if len(args) < 3 or not all(args[:3]):
        fail("usage: factory-adopt.py <skill> <factory-dir> <product-dir> [--new] [--take <path>]...", 2)
    skill, source, product = (os.path.abspath(arg) for arg in args[:3])
    new, wanted, rest = False, [], args[3:]
    while rest:
        word = rest.pop(0)
        if word == "--new":
            new = True
        elif word == "--take" and rest:
            wanted.append(os.path.normpath(rest.pop(0)))
        else:
            fail("%s is not an argument of this script" % word, 2)
    if not new and not wanted:
        fail("nothing to take: name a file of the folder with --take", 2)
    for file in ("PLAN.md", "team.tsv"):
        if not os.path.isfile(os.path.join(source, file)):
            fail("%s is not the factory folder of a round: it has no %s" % (source, file))
    round_ = Round(skill, source)
    adoption = Adoption(round_, product)

    # What was asked for by name is refused aloud, before anything is written.
    refused = [(rel, adoption.refusal(rel)) for rel in wanted]
    refused = [(rel, why) for rel, why in refused if why]
    if refused:
        fail("; ".join("%s is not taken: %s" % pair for pair in refused))

    report = []
    asked, by_itself, named, left = [], [], [], []
    if new:
        for rel in ("PLAN.md", "team.tsv", "factory.env"):
            if os.path.isfile(os.path.join(source, rel)) and adoption.take(rel):
                by_itself.append(rel)
        for rel in own_files(round_):
            why = adoption.refusal(rel)
            if why:
                left.append("%s (%s)" % (rel, why.split(":")[0].split(",")[0]))
            elif adoption.take(rel):
                by_itself.append(rel)
    for rel in wanted:
        if adoption.take(rel):
            asked.append(rel)
        else:
            report.append("  %s is as the template of the skill has it: there is nothing to take" % rel)
    outside = []
    if new:
        inside, outside = named_by(round_, adoption.files["PLAN.md"][0] or "")
        # Listed, and taken only when asked by name: a person knows which of them last.
        named = [rel for rel in inside if rel not in adoption.files and not round_.is_script_of_the_skill(rel)
                 and not os.path.isfile(os.path.join(round_.templates, rel))]

    adoption.write()

    if by_itself:
        report.insert(0, "  taken into factory/: " + listed(by_itself))
    if asked:
        report.append("  taken into factory/, as asked: " + ", ".join(asked))
    if named:
        report.append("  the plan names these files of the round, and they were not taken: " + listed(named))
        report.append("    a document that lasts is taken with --take; what was of one round, or is of one machine, stays there")
    if left:
        report.append("  not taken: " + "; ".join(left))
    if "PLAN.md" in adoption.files:
        report.append("  factory/PLAN.md has the goal and the queue of the template again: each round fills its own")
        if round_.name:
            still = sum(1 for line in (adoption.files["PLAN.md"][0] or "").split("\n")
                        if re.search(r"(?<![A-Za-z0-9_-])%s(?![A-Za-z0-9_-])" % re.escape(round_.name), line))
            if still:
                report.append("  %d line(s) of the plan still name the round, \"%s\": they were written for it" % (still, round_.name))
        if adoption.extra_sections:
            report.append("  sections of the plan that the template does not have: " + "; ".join(adoption.extra_sections))
            report.append("    keep what lasts from round to round, and take out what was of one round")
    if adoption.homes:
        report.append("  the home of whoever ran the round is named in: " + ", ".join(
            "%s (%d%s)" % (rel, count, ", now ~" if rel in adoption.rewritten else "")
            for rel, count in sorted(adoption.homes.items())))
        report.append("    write there what is true on every machine: what is of one machine goes in local.env, which is not committed")
    if outside:
        report.append("  the plan names files of this machine outside the folder of the round: " + ", ".join(outside))
        report.append("    nobody else has them. What a round needs to read from them goes in factory/docs/; a secret, and what is of")
        report.append("    one machine, stays where it is")
    if new:
        differ = differing(round_, set(adoption.files) | {"PLAN.md", "team.tsv", "factory.env"})
        if differ:
            report.append("  the round has these otherwise than the templates of the skill, and they were not taken:")
            report.append("    " + ", ".join("%s (+%d -%d)" % row for row in differ))
            report.append("    a difference is a change of the product, or the skill's own change since the round was made:")
            report.append("    nothing in the folder says which. To take one: factory-init.sh --take <path> --from %s --product %s"
                          % (source, product))
        report.append("  not read: board/, tmp/, tools/, state/ and wt/")
    print("\n".join(report))


if __name__ == "__main__":
    main()
