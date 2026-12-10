# Security

## What to report

A factory runs coding agents on your machine, as your user. That is what it is for, and [README.md](README.md), "Before you start", says what follows from it. An agent that does what its model decides is not a vulnerability of this repository.

A vulnerability here is a script or a template of the factory that does what it should not. For example:

- a script that runs as a command some text that it read from a board, from a plan or from a file name;
- a lock that lets two holders in, or that a command can take from a holder that is running;
- `bin/factory preflight` passing a head that it says it refuses;
- the page of `bin/factory view` answering somebody who is not on your machine, showing a text of a board as markup, or changing anything.

## How to report

Report it in private, with GitHub's form: the "Security" tab of this repository, then "Report a vulnerability". Say what you ran, what happened, and the `version` in the front matter of your installed `SKILL.md`.

When the form is not there, open an issue that says only that you have a security report, without its details.

## Versions

Fixes go in the latest version. Earlier versions get none.
