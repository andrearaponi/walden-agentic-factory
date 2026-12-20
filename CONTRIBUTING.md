# Contributing

One person maintains this project. Issues and pull requests are welcome, and an answer can take a few days.

## Before you open an issue

- A problem with the `walden` CLI goes to [Walden](https://github.com/andrearaponi/walden/issues), and a problem with Herdr Core goes to [Herdr Core](https://github.com/herdrdev/herdr-core/issues).
- For a problem with a round or with a script, say what you ran, what the factory did, and what you expected. Give the versions: the `version` in the front matter of the installed `SKILL.md`, `hc --version`, `walden version`, the agent CLI with its version, and the operating system. The output of `bin/factory status` helps.
- A lesson of one of your rounds is welcome as an issue. A retrospective never edits the skill: it writes what the round would teach it under "To propose to the skill" of `RETRO.md`, with the evidence, and you decide whether to send it here.
- Remove what is private first. The boards, the logs and the output of the scripts carry the names and the paths of your repositories.
- A vulnerability is reported in private: see [SECURITY.md](SECURITY.md).

## What a change needs

- **The checks pass.** `tests/run.sh` runs all of them, and `tests/run.sh status` runs only the files whose name contains that word. They need bash, python3, git and Go, they use shellcheck when it is installed, and they start no agent. Use the scratch `hc connect` fixture in [verify-factory](.agents/skills/verify-factory/SKILL.md), never your Core instance. For the Go code, `gofmt -l .` prints nothing, and `go vet ./...` and `go test ./...` pass. CI runs these checks on Ubuntu and macOS. For the separate portability check run `env PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` in an environment with Go on that exact path. Report any missing tool rather than adding another directory.
- **A script has a test.** A change in what a script does comes with a check that fails without it. `tests/formats.test.sh` binds what a template or a role tells an agent to write to what a script reads: when a format changes, it changes there too.
- **A rule has something that holds it.** A rule of `SKILL.md`, "What holds a factory together", needs its row in section 11 of `references/lessons.md`. The row says which script or check holds the rule, and what is left to text. `tests/lint.sh` fails without it.
- **A lesson has its evidence.** A lesson goes in `references/lessons.md` with the numbers of the round that taught it. Keep one only when it will still hold in six months and would change what an agent does. Leave out the names of people, products and repositories.
- **The scripts stay portable.** The Go runtime uses only the Go standard library; `install.sh` and the shell helpers of `tests/` run on bash 3.2, which macOS ships. They have no other dependency.
- **The roles stay short.** A role is a system prompt, and `tests/lint.sh` limits its lines.
- **The changelog says it.** [CHANGELOG.md](CHANGELOG.md), under "Unreleased", says what a user of the skill will notice.

## How the text is written

The documents are in English, in plain sentences that are understood at the first reading. `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md` have the rules that this repository follows.

## A release

A version is the `version` in the front matter of `SKILL.md`, the first numbered entry of [CHANGELOG.md](CHANGELOG.md), and a tag `v<version>`. The `factory` binary reads its version from `SKILL.md` embedded via `skill.go`. `tests/lint.sh` checks that `SKILL.md` and `CHANGELOG.md` agree, and `internal/telemetry` checks that the telemetry resource version equals `SKILL.md`.

## Licence

By contributing, you agree that your contribution is licensed under [Apache-2.0](LICENSE).
