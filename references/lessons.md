# Lessons from the first rounds

Everything in this skill comes from running it, except the rules of section 12: those were adopted from someone else's practice. A round judged nine of them on 2026-11-26, and they are now in the sections they belong to; three still wait for a round that exercises them. This file keeps the evidence, so that a rule can be judged, and changed when the evidence changes. After each round, add what it taught and correct what it disproved. What the rounds taught about one agent CLI is in [agent-clis.md](agent-clis.md), next to the rule it led to.

Contents:
- The round in numbers
- 1. The operator is the critical path
- 2. Size the team on the queue
- 3. Proofs must measure the real effect
- 4. Check the premise
- 5. Integrate early, and test with fresh eyes
- 6. The orchestrator must not stop
- 7. Take care of the machine
- 8. What worked
- 9. What was not worth it
- 10. Still open
- 11. The rules and what holds them
- 12. Adopted, not yet judged by a round

## The round in numbers

One round, on a product made of five repositories, with five to seven agents.

- **14 items** delivered, about 250 commits.
- **27 hours** to finish development, **42** to have everything merged on the base branches, **47** to have a release candidate with its testers.
- **CI green at the first attempt** on the four pull requests the operator merged.
- **No blocker in any review.** About 20 major findings, nearly all found while reading specifications. About 200 minor ones.
- **Implementation of one item:** from 26 minutes to 2 hours 40, with an implementer free. From the first log line to "ready", waits and nights included: from 3.5 to 22 hours.
- **About 8,900 model responses** and 9,400 tool calls.
- **Cost by role:** spec writer 27%, implementers 32% (three at the peak), reviewer 21%, orchestrator 17%, tester 2%.
- **59 questions to the operator.** 25 of them were non-blocking and were never needed before the end.
- **Six changes of process** during the round, each decided by the operator.

A later round, on 2026-11-26: one new repository, six features and three maintenance items, six to eight agents, all on Claude Code.

- **9 items** delivered in one pull request of 267 commits. CI green at its first run, and the end-to-end suite green on the base branch after the merge.
- **11 h 37 min** from the first agent to the pull request. For 2 h 57 min of them every agent stood still at the usage limit of the session.
- **No blocker in any review.** 20 major findings in 39 rounds, and 74 minor ones. 23 delta passes, of which 9 found something.
- **8 questions to the operator,** answered after 6 minutes at the median, and 23 choices taken by default.
- **Cost by role,** on the 28 sessions of 35 that had ended: spec writer 41%, reviewer 37%, implementers 22% (three at the peak). The orchestrator and the tester are not in it.
- **The delivery took 2 h 44 min** after the round was integrated and tested.

A third round, on 2026-11-27: the page of that repository, in six items, three of them revisions of existing specifications. Six agents, all on pi.

- **6 items** delivered in one pull request. CI green, and the end-to-end suite green on the base branch after the merge.
- **A test with real agents on a real machine,** hours after the merge, found what the stand-in agents of the suite had hidden: a tall pane left the view on blank rows.
- **23.5 hours** of log, with a night in it. The last item was ready after 12.4 hours. The final verify then took about 4 hours, because it ran twice.
- **1 blocker, 15 major and 34 minor findings** in the reviews. 14 delta passes, all clean.
- **17 decisions of the operator,** all as recommended. The median answer came after 1.3 hours, and the longest, overnight, after 10.6.
- **Cost by role,** at list prices: spec writer 39%, reviewer 32%, orchestrator 15%, the two implementers 11%, tester 3%. The implementers and the tester ran on a smaller model than the spec writer and the reviewer.

## 1. The operator is the critical path

What happened:
- Two agents waited eight and a half hours, overnight, each on a confirmation in a pane that nobody was looking at.
- Questions asked in the evening waited nine to thirteen hours. By day the answers took from four minutes to two hours.
- One evening the whole factory stood idle for three hours behind a single question.
- Nearly every answer, when it came, was "as you recommend".

Why: nothing notified the operator, foreseeable decisions were asked when they became urgent, and the operator did not know that anything was waiting.

What the factory does now:
- a blocking question notifies at once (`bin/factory ask` for the operator), and the status view says when everything waits on the operator;
- every question carries its options and a recommendation;
- the decisions that the next hours will need are raised before the operator leaves;
- non-blocking questions are decided by default and listed at the end;
- what an agent may do without asking is settled at setup. A confirmation that appears in a pane nobody watches is a stopped agent.

The round of 2026-11-26 ran with the choices that can be undone taken by default:
- 8 questions reached the operator, against 23 choices taken by default. No question was unneeded, and no default was contested.
- The median answer came after 6 minutes. The longest took 1.9 hours, and its item went on under a condition meanwhile: nobody was idle.
- Two questions were answered with an option that had not been offered: the options had assumed a vendor.
- The 23 defaults were never brought to the operator before the pull request, and its description had to say so.

The round that released version 0.6.0 of this skill (2026-12-11) showed another way a question stalls a round:
- The assistant opened a blocking dialog for two non-blocking questions while items were still in flight. Nothing could wake it until the operator answered, 3 h 52 min later, and three merge requests waited behind it.

So while any item is not integrated, the assistant asks in its message and keeps `bin/factory wait` running. A dialog waits for delivery, when no merge request can arrive.

The round that released version 0.7.0 of this skill (2026-12-12) showed that naming an overnight risk is not enough without a default:
- At 22:30 the assistant told the operator that a parity check against the previous release was the likeliest thing to wait for morning, and asked for no default.
- That question arrived at 00:05 and held three items for 7 h 10 min until morning.

So before the operator leaves, the assistant reads what the items in flight can still find overnight and asks for a default on each reserved decision, recorded with `bin/factory decide --by operator`. When the question arrives, the assistant answers it at once with the default and lists it in the morning report.

## 2. Size the team on the queue

What happened:
- For five hours one implementer had six or seven items waiting, while the spec writer and the reviewer were free.
- With a second and a third implementer, items closed in 26 to 51 minutes each.
- The third implementer took the item on the critical path at once, and the expected end of development moved about two hours earlier.
- Reproductions of bugs, first given to the implementer, moved to the reviewer whenever it was free.

Limits met:
- the end-to-end stack serves one run at a time, so its queue grew with the team;
- timing-sensitive tests failed when several suites ran together;
- items changed hands four times against the rule, when an implementer was free and the owner was not. Nothing broke, but the new owner had to rebuild the context.

What the factory does now: it starts with two implementers, adds one while approved items wait, and removes it when its queue is empty.

The round of 2026-11-26 had the queue one phase earlier:
- one spec writer specified six features. For two hours the implementers waited for an approved specification, about 113 minutes in all;
- after that it was the other way round: the spec writer waited about three hours in all for implementations.

So the factory also adds a second spec writer, when two implementers are free and features wait for their specification. No round has run with two yet.

## 3. Proofs must measure the real effect

What happened:
- Four proofs that could not run, or that contradicted a criterion of their own specification, reached an implementer: an unclosed quote, a match on a line that the test runner prints in colour, a count that had changed months before, a check that forbade a name another criterion required. Each stopped the implementer and sent the item back.
- Two more were caught by the critical reading: they expected one passing test where the runner always reports two.
- One proof computed its expected values with the code under test. It could never fail.
- One demonstration passed on the base commit as well: it showed nothing.
- One design rested on an algorithm tried only on unrealistic data. The specification was re-read nine times.
- One item proved that an option was passed to a process, not that the process obeyed it. It did not. The live test found it, by reading what the running system actually sent.

What the factory does now:
- the spec writer runs every proof once before approving the tasks: it must run, and fail on today's code for the right reason;
- a criterion about what a running system does names where that is observed;
- the reviewer checks both, and breaks the change in a clone to see a test fail.

The round of 2026-11-26, in which a finding was a blocker or a major only with the run that showed it:
- 20 major findings, and 17 had the run next to them. The 3 without were readings of a specification, with the sentence and a `file:line`.
- 23 delta passes on the commits made after a verdict. 9 found something, 4 of them a major: the merge of one item into another, a clean verdict that was retracted, a proof that passed by chance, evidence made stale by a later commit. The delta pass stays.
- A proof passed, and failed 499 times in 1000 start phases. It took three fixes. The rule of the third round did not stop the third: it counted two majors in a row, and the second finding was a minor. Before the third fix the reviewer ran the proof a thousand times, and that closed it. A rule that counts nothing has since taken the place of the count of rounds. From the first repeat of a finding, somebody who corrected nothing says why before the next correction (the plan, "When a defect comes back").
- The isolation test of a harness could not fail: it compared the inode and the modification time of a socket, which a connection does not change. The reviewer showed it with a decoy socket.

The round of 2026-11-27, in which the assistant approved each phase and round 0 came after the approvals:
- Three times a round 0 superseded approvals: of a design and its tasks, of a design, and of the revisions of two specifications. It found 1 blocker and 9 majors in those texts. The round before had the same count: three approvals of tasks superseded within minutes.
- The reviewer found them by running: a proof that passed on today's code, a proof that passed with the feature broken, a layout that overlapped when its classes were built. One it found in the source of a library.
- The approver had read the same texts before round 0, and had found one problem, in part.
- Each cost a revision and a second approval.

So an approval reads what round 0 left, not what round 0 will change. A design and a task plan are approved after the reviewer's reading, through `bin/factory approve`. Requirements with a risk, or in doubt, are read first too and the others are not: that rule is newer, and section 12 has it. The command refuses when the log has no round 0 of the item, when the last one found a blocker or a major, and when the specification, up to the phase it approves, is not the text that round 0 read. It compares the text below the front matter: Walden rewrites the front matter at every gate, and a commit that changes nothing else asks for no new reading.

## 4. Check the premise

What happened:
- One item was opened on a wrong diagnosis. Its cause was read three different ways in 105 minutes, and each correction came from data that the factory's agents were not allowed to read: the logs of the operator's own environment.
- An option chosen by the operator had wider effects than the question had described. The reviewer found it reading the specification, and the question went back.
- A list of dependency upgrades, presented for approval, missed three facts. The reviewer corrected it before the decision.

What the factory does now: the spec writer and the reviewer confirm the cause before the design, an unconfirmed premise is written as a question, and the assistant verifies what it can before it asks the operator.

In the round of 2026-11-26 the reviewer wrote the reach of each change as one fact at round 0. It found 3 major problems, and each changed a design before any code: two items that designed the same two files in two shapes, a test harness without the settings of another item, and backends that another item would have refused. One of the three was missed at the round 0 of its own item, and found while reading the next. No question went back to the operator.

## 5. Integrate early, and test with fresh eyes

What happened:
- All the items were merged together for the first time when development was over: 19 merges in 45 minutes.
- Seven textual conflicts, all predicted the day before with `git merge-tree`.
- Three places where two items merged cleanly and did not build together.
- One resolution that was right and that no test held: the reviewer broke it, and every test still passed.
- A tester agent then followed a checklist on the integrated build: 48 steps passed on each of two builds. It found two defects that specifications, reviews and suites had missed, and an item whose fix did nothing.
- The checklist itself had two wrong steps: restart commands that would have silently put the old build back. They were caught on reading, before use.
- One pull request per repository, from the integration branches, was merged the same day. The base branches were byte for byte the tree that had been tested.

What the factory does now: it integrates as soon as two items are ready, the reviewer checks the resolutions, a tester that built nothing tests the whole, and delivery starts from the tested tree.

The round of 2026-11-26:
- Eight integrations, each compared with the prediction of `git merge-tree`. The first, with only two items, found that the plan's end-to-end command failed on the length of a socket path.
- Three items wrote the same option of the test harness in parallel. Their branches conflicted pairwise in six files, and each merge needed a delta pass. No design said which shared file another item was changing.
- Ten lines of approved specifications held the absolute path of the factory folder, in the operator's home. The writer, the reviewer and the approver had each read them. A search found them at the delivery, and the correction took 16 approvals and 29 commits.
- Walden binds a proof to the whole tree. A commit of documentation after the evidence made 42 proofs stale, and running them again took 57 minutes. At the first complete integration the evidence of five features of six was stale, because each had been proven on its own branch. Nobody had looked: the checks on the whole ran `walden validate`.
- No item owned the documentation, so one was added at the delivery. With the two points above, the pull request came 2 h 44 min after the manual test.
- The pull request added the repository's first CI workflow, and no run started for 19 minutes. Closing and reopening it, with the operator's OK, started one. The cause is not known.
- The tester ran 43 steps in 3 sessions, and found the one step that every automated proof had missed. The verify skill of the repository was built as the second item of the round, and no restart put an old build back. Of the checklist, 3 steps were corrected before use and 4 after it.

So the factory also checks a head with `bin/factory preflight`, on an item before it is ready and on the head before the push: it searches the tracked files for paths of the machine and of the factory, and asks Walden whether the evidence is stale. The evidence of a delivery is its last commit. A design names the files that another item also changes.

The round of 2026-11-27:
- `preflight-delivery.sh` found no local path, on any item and on seven integration heads. With `--all` it refused the head once, before the push: the evidence of all six features was stale.
- The final verify ran twice, about two hours each. Three screenshots of the README were taken again after the evidence was committed. The assistant had reasoned that no feature names those files. Walden judges every commit after the evidence, not the files that a feature names.
- The rule was already in this skill, as a sentence: the evidence is the last commit. Nothing stopped the commit. The refusal of `--all` came after it, and the second run was then owed.
- The plan had counted one hour for the verify, from the round before. With proofs that drive a browser it took two.
- The tester ran four sessions in a real browser. The three defects of the interface that the round found came from it. Each needed data that no item had used: names of 32 characters, a long refusal. The screenshots of the items had the short names of the fixtures.
- Correcting them took about four hours for two of them, through the requirements of two items, and an hour and a half for the third, a change of one word.

So the plan now names the last repository change before the verify, and the time of one run. And an interface is tested with its worst-case data: the interview asks for the longest values and the widths, and the plan gives them to the screenshots and to the checklist.

The round of 2026-12-04 (five features delivered in one pull request):
- Each of the five features ran the whole test suite twice in its own proofs. The final verify took about 2 hours.
- The pull request was merged while the macOS job of CI still ran. The job then hit its time limit, on the pull request and on the base branch.

So, when features ship together, the whole suite runs at integration and not in each feature's last task. And a pull request merges only when every CI job has finished.

The round that released version 0.3.0 of this skill:
- The reviewer read the documentation after the final verify of five features had passed, and found a major in the release notes. The fix changed only text, and the verify ran again: about 55 minutes.
- The version bump was planned as a step of the delivery. At integration it broke two acceptance criteria, which pinned the version and the heading of the unreleased changes. It took a revision, a new item, a reading and three approvals, about 1 h 30 min, after every other item was integrated.
- A revision was first written in the integration worktree. `approve.sh` refused it, as it is made to, and one round of questions was lost. The rule was in the script, and no text said it.

So the documentation is read before the final verify, a release is an item of the Queue from the start, and the integration worktree only receives merges.

The round that released version 0.3.1 of this skill (2026-12-07):
- Two items each added lines under `[Unreleased]` of `CHANGELOG.md`, conflicted at integration, and resolving the conflict cost a new verify of 20 minutes.
- Issue #5 (lesson 2, from the round of 2026-12-02) proposed the same rule.

So in a round that releases, only the release item writes `CHANGELOG.md`. Every other item writes its changelog line in the Implementation section of its board, and the release item gathers them.

The rounds that released versions 0.5.0 (2026-12-10) and 0.6.0 (2026-12-11) of this skill ran on Linux while CI also tested macOS:
- In the 0.5.0 round, macOS CI found defects twice after the final verify had run, and the two extra verify runs took 3 h 40 min in all.
- In the 0.6.0 round, macOS CI found one more defect after the final verify, and the extra verify run took 72 minutes.

So when CI covers a platform that the factory machine does not have, the assistant checks the release branch with `bin/factory preflight`, pushes a draft pull request after the operator's OK, and starts the final verify only after every platform job in CI is green.

The round that released version 0.7.0 of this skill (2026-12-12) showed two gaps before the final verify:
- 250 test lines broke a repository-wide guard held by the proofs of two features that no item of the round touched. Five item verifies and four code reviews missed them. A 13-minute dry verify of all 19 features on a clone of the merged tree caught them before the release branch. A trial on 2026-12-12 showed that running the dry verify on a shallow clone breaks proofs that read git history.
- The plan kept an older round's estimate of 16 minutes per feature, which promised 4 to 5 hours for delivery. All 19 features ran in 13 minutes in the dry verify.

So before making the release branch, every feature is verified on a full-history clone of the merged tree with `walden verify <feature> --all --check` through the lock, and the plan uses that measured time for the final verify instead of copying an estimate from an older round.

## 6. The orchestrator must not stop

What happened:
- The orchestrator ended its turn with a worker in flight. The factory stood still for a quarter of an hour, until someone looked.
- A worker wrote BLOCKED inside a log line instead of on a line of its own. Nobody saw it for 53 minutes.
- The orchestrator gave four agents a wrong instruction about the search path. The reviewer noticed because a tool answered differently.
- A cleaning command with one argument too few removed the name of an image for a minute.
- A backup script written by the orchestrator had three major problems in two readings by the reviewer. The third version, used on real data, handled a case the first would have got wrong.

What the factory does now: a worker closes its step with a command, `bin/factory done` or `blocked`, and the orchestrator waits with `bin/factory wait`, which returns for that event; the status view reports a factory where nobody works; the orchestrator does not clean shared resources; and operational scripts are reviewed like code.

The round of 2026-11-26, which the usage limit of the session stopped twice:
- the workers were at work again within a minute of each reset, from their boards, and nothing was redone;
- the orchestrator's turn ended at the limit with three workers in flight. The limit leaves no time to write a `PAUSED` line, and nothing wakes an orchestrator whose turn is over: it needed a prompt;
- six times a step waited more than 15 minutes for the next one, outside the two stops, five of them 27 to 42 minutes: behind the one spec writer, behind the lock, or behind a hand-off that nobody had made;
- eight findings, all minors and nits, had no owner when the pull request was written: "if it wants", "to decide", or nobody;
- twice the reviewer ran `walden verify --check` outside the lock. Its role listed it among the read-only commands, and it runs the end-to-end proofs.

So `bin/factory status` also lists a finding that has no owner, and a commit of an open item that no line of its board follows, and the reviewer's role says what `walden verify --check` runs.

## 7. Take care of the machine

What happened:
- The disk filled up three times in twelve hours. Every end-to-end build left several gigabytes of unnamed images.
- Test suites left dozens of containers and hundreds of anonymous volumes behind.
- A proof installed a tool at its latest version, and replaced the machine's binary with one that the installed toolchain could not build.
- A stash in a worktree touched the stash shared with the operator's checkout.
- A plain copy of a worktree shared its HEAD and index with the original: a checkout in the copy moved the original.
- Two branch names were still on the remote, left by merged pull requests.
- End-to-end builds moved the image tags that the operator's running environment used. The wrapper put them back every time, and that environment was never damaged.

What the factory does now: exclusive resources run through `bin/factory lock` with hooks that save and restore shared state, `bin/factory worktree` refuses a branch name in use, and the plan forbids stash, plain copies and unpinned installs.

The round of 2026-11-26 left less behind, and still something: a backend of an early run that listened on `127.0.0.1` for 14 hours, a stand-in `ssh` that looped for 20 minutes, two files in `/tmp` and two in a folder of the operator's home. Each check of "nothing left running" had looked only for the processes of its own run. Three times an `rm` on a path held in a variable stopped at the approval of Claude Code, and was left to decline.

Measured outside a round, on 2026-11-25, with `tests/with-lock.test.sh`:
- A holder killed between its two hooks left the shared state as its command had written it. The next holder removed the dead lock, and its pre hook saved that state as the one to put back. One line on stderr was the only trace.
- A hook that assigned the name `LOCK` made the wrapper remove that path when it released the lock.

In the first rounds the wrapper put the tags back every time. This case needs a holder that is killed, and a test found it, not a round. Since then the lock keeps a journal of its holder. A call that finds the lock of a dead holder that had reached its hooks marks the resource dirty, tells the operator and exits 76, until `--recover` or `--clear`. The hooks keep what they save in `$LOCK_STATE`, so that the post hook can run again in a new shell, and the wrapper's own names are read-only.

The round of 2026-11-27 had one lock for four uses: the end-to-end suite, `walden verify`, the tester's instance, and the screenshots.
- `walden verify` of one feature held it for 20 to 30 minutes. A change of one line took 74 minutes, most of them under the lock.
- A merge moved the head of the integration worktree one minute after the end-to-end suite had started there.
- The build of the integration checks ran outside the lock. It rebuilt the output folder while the tester's instance served it, and the tester saw a page that was half built.

So the build and the suite of a shared worktree run in one call of the lock. `bin/factory lock` records the worktree of its command and the commit it is at, and `bin/factory status` lists a worktree whose head moved while the lock is held.

The round of 2026-12-02 (seven items on a greenfield desktop application) exercised the dirty-lock rule live and found two more failure modes:
- A long mutation-testing command under a shared build-cache lock stopped before its post hook ran. The lock wrapper marked the resource dirty in `incidents.log` (cleared in 7 minutes); zero agents retried on the dirty cache, and dependent items stopped cleanly with `BLOCKED`.
- A UI integration test hung for 25 minutes on loopback sockets while holding the shared build lock behind an unguarded `| grep` pipe without `set -o pipefail`, silently blocking other items until manual `SIGTERM` freed the child so the post hook could run.
- Locked-screen live GUI runs during item work returned `RESULT INCOMPLETE` and skipped real accessibility checks, hiding both a systemic accessibility gap (missed by 360 headless tests and 4 reviews) and a locked login Keychain in an SSH `Background` session until post-integration manual testing.

So the dirty-lock rule moves here from section 12 with live round evidence; `bin/factory status` flags any lock held longer than `LOCK_STALE_MINUTES` (15 minutes by default, `FACTORY_LOCK_STALE_MIN`), `bin/factory lock` gains `--run-timeout` so a hung command stops cleanly with its post hook intact (exit 124), the roles forbid unguarded `cmd | grep` without `pipefail` and reject skipped/incomplete live checks as a pass, and the setup interview checks host prerequisites (toolchain, disk, GUI display and Keychain access) before launching workers.

## 8. What worked

- **The critical reading of specifications before code.** It found almost every major problem, at the price of a paragraph each.
- **Delegated approval with a testability matrix.** No phase waited for a person to approve a document.
- **The board as the single source,** with one script that shows it.
- **Questions with a recommended answer.**
- **More implementers while the queue lasted.**
- **A wrapper for the exclusive resource.**
- **Local integration, then one pull request per repository.**
- **A tester agent with a checklist.** About 2% of the cost of the round.
- **A second complete test on the build that ships,** after the merge.
- **A backup that is read back,** and a restore reviewed before it was needed.
- **The specifications validated with the CI's own tool versions** before the pull requests.
- **An OK with conditions.** The operator's OK to push named three conditions. The delivery went on for 2 h 40 min without the operator, and each condition was checked on the head that was pushed.
- **A reviewer that is free.** In one minute it found 4 contradictions between the approved requirements of three items.
- **Premises proven first.** Two premises of a test harness took 2 minutes to prove, while another item waited for an answer.
- **The check after the merge:** the same tree, CI on the base branch, and the end-to-end suite on the base branch.
- **Actions above the level of text.** Of five actions that a retrospective proposed, four were a script or a template field with a line under Attention. The operator chose two of them.
- **Round 0 before approval (`approve.sh`), framework skills, worst-case UI fixtures, and `view.py`.** In the 7-item round of 2026-12-02: all 6 specifications passed round 0 before approval with zero approvals superseded (~24 majors caught pre-code); two framework skills were loaded 65 times across four roles; worst-case UI fixtures surfaced a layout clip and a live accessibility defect before delivery; one final `walden verify` (~10 min across 6 features) ran cleanly after the last README commit with zero commits after evidence; `view.py` ran cleanly for the full 7.7 h; and the retrospective updated only the product factory while opening issue #5 on the skill.

## 9. What was not worth it

- **Non-blocking questions asked anyway.** 25 of 59 stayed open to the end, unused.
- **Full review rounds for minor findings.** One item went through seven rounds, and four revisions of its specification after the code, without a single major finding.
- **Re-verifying the evidence of other features at every task.** For one item it took 31 minutes, against 16 of implementation. A one-line fix to a document made every proof of a feature run again.
- **Maximum reasoning effort for every role.** Not measured, and the tester did well with less.
- **A full `walden verify` for a change of wording.** About 112 minutes of the lock for two passes over 42 tasks, which proved nothing new: no product code had changed. The order "every other commit, then the evidence" saves the second pass, not the first.
- **Approving again a document whose text did not change.** Of 16 approvals for one correction of wording, several changed only the front matter, because a design had been approved again.
- **The approver's reading before round 0.** In three approvals it found one problem, in part, and round 0 then found 1 blocker and 9 majors in the same texts. Its value is after round 0, as a check that the findings are closed.
- **A change to the repository after the final verify.** Three images cost two more hours of the lock.
- **One conversation of the reviewer across items.** In the round of 2026-12-04 it covered five items, reached 1.03 million input tokens and made 37% of the cost of the round. So the role of the orchestrator and the plan now name the reviewer: one of its conversations holds one item.

## 10. Still open

- More than three implementers on one machine.
- Several factories running active rounds at once on one machine. The names and the locks are made for it; no two rounds have run concurrently yet.
- A second spec writer: one was the queue for two hours in two separate rounds of six features, and no round has run with two. A second reviewer: it was never the queue.
- Daily integration from the first ready items: decided after the first round, not tried yet.
- The right reasoning effort for each role (in the 2026-12-02 round, a mid-tier model on the second implementer delivered half the UI items at 2.4x lower estimated cost than the top-tier model on the first implementer, with comparable review quality).
- How to reach the operator outside working hours, and what the factory may decide alone meanwhile.
- Who approves a phase when the spec agent cannot. The assistant's approval, a second reading of 1 to 4 minutes per phase, caught three things and missed three, among them the ten lines with a local path. Round 0 read the same documents and caught more. In the round after it, the same reading came before round 0 and found one problem, against the 1 blocker and 9 majors of round 0.
- Planning the delivery at the interview: its documentation, a first run of a new CI workflow, the confirmation of the choices taken by default before the pull request. Proposed after a round whose delivery took 2 h 44 min, and not chosen for the next round.
- Sizing a round on the five-hour session of a subscription, and writing what each agent does at its limit. Proposed after a round that the session stopped twice, and not chosen for the next round. [agent-clis.md](agent-clis.md) has the numbers.
- A change of wording that does not make Walden's evidence stale, and a commit that touches no file of a feature. It is a question for Walden, not for this skill: [issue 92 of Walden](https://github.com/andrearaponi/walden/issues/92).
- `close.py --remove-merged` closing a shipped round whose pull request was merged. The round of 2026-12-02 started from a product factory and wrote its retrospective actions back into it, and `factory close` has full test coverage, but no shipped round has run `--remove-merged` live yet.

## 11. The rules and what holds them

A rule that only a sentence holds is skipped sooner or later, and nothing fails when it is. This table pairs every rule of `SKILL.md`, "What holds a factory together", with the script or the check that holds it. What is left to text has a line of the backlog below, or the reason why no check can hold it. `tests/lint.sh` fails when a rule has no row.

When a round shows that a rule was broken, look at its row first. A rule that was already here, and that nothing held, is a repeat: its fix goes one level up, not into one more sentence. `assets/factory/skills/correct/SKILL.md` has the levels.

| Rule of `SKILL.md` | Held by | Text only | Backlog, or why no check can hold it |
| --- | --- | --- | --- |
| 1. The operator's answers are the critical path | `bin/factory ask` alerts the operator at once for a blocking operator question. `bin/factory status` says when nobody works and questions wait. `bin/factory metrics` times the answers, and counts how many were as recommended | sorting a question before it is written; raising decisions before the operator leaves | No check: whether a choice can be undone, and what the night will need, are judgments. The numbers of `bin/factory metrics` show the result |
| 2. The team is sized on the queue | nothing | all of it | Backlog 1 |
| 3. A specification is read critically before any code | `bin/factory approve` approves a design or a task plan only after a round 0 of the reviewer that found no blocker and no major, and only the text that round 0 read | the reading itself: two agents run every proof by hand; approving through the command, and not with Walden's own command; asking for the reading of requirements with a risk | Backlog 2. No check for the others: Walden's command stays within reach of every agent, and the log does not say that a risk applied |
| 4. One writer per worktree, and never the operator's checkouts | `bin/factory worktree` starts from the fetched base, refuses a branch name in use, and sets no upstream | the holder named in the board; no `git stash`; no plain copy of a worktree | Backlog 3, for the stash. For the holder, no check: git does not record which agent wrote |
| 5. Exclusive resources go through the lock | `bin/factory lock` and the hooks (with `--run-timeout` for commands that can hang). A holder that dies leaves the resource dirty: exit 76, a notification, and a line under Attention in every factory. `bin/factory status` says when the head of a worktree moved under the command that holds a lock there, and when a lock has been held longer than `LOCK_STALE_MINUTES` | running the command through the lock; building a shared worktree in the same call; writing the hooks as `hooks/README.md` asks | No check for the first two: the command belongs to the repository and stays portable, so it cannot refuse to run outside the lock. Backlog 4 and 5, for the lock itself, and 25 |
| 6. Integrate early, and test the whole with fresh eyes | `bin/factory worktree integration` makes the branch, without an upstream | when to start; a tester that built nothing | Backlog 6 |
| 7. The orchestrator never leaves work in flight with nothing to wake it | `bin/factory wait` returns for what concerns the orchestrator, and the assistant's wait reports an orchestrator that is free with no wait running. `bin/factory status` says when nobody works with items open, when the factory is paused, and when a commit of an open item has no line of its board after it for 15 minutes. `bin/factory pending` says whether a wait of its caller runs, and tells the assistant whether one of the orchestrator runs | starting the next wait; finding out whether the CLI calls the chat again | Backlog 7, 12 and 23 |
| 8. Nothing leaves the machine without the operator's OK | `bin/factory worktree` sets no upstream, so a bare `git push` has no target. `bin/factory preflight` refuses a head that names this machine or the factory in a tracked file, that differs from its worktree, or whose Walden evidence is stale | pushing, opening pull requests, commenting; running the command before "ready" and before the push; what a commit message says; committing nothing after the final verify, which the plan names in a field | Backlog 8, 11 and 24 |
| 9. The process changes by decision, not by drift | nothing | all of it | Backlog 9 and 26 |

**Backlog:** what a script or a check could hold, and does not yet. A retrospective does not edit it. Whoever maintains the skill adds to it what they accept from the proposals of the rounds, "To propose to the skill" in each `RETRO.md`, and takes from it the next changes of the skill.

1. `bin/factory status`: a line under Attention when three items have an approved specification and no implementer, and one when two implementers are free and features wait for their specification.
2. A script that runs every proof of a task plan on the base, and expects each one to fail. Today the spec agent and the reviewer both do it by hand.
3. `bin/factory status`: a line when the stash of a repository grew after the round started.
4. A kernel lock for `bin/factory lock`, and recovery without a command. Two waiters that find the same lock of a dead holder can both take it: read in the code, not reproduced.
5. A model of the lock and its hooks, checked before two factories share a machine.
6. `bin/factory status`: a line when two items are ready and no integration worktree exists.
7. A watcher that prompts the orchestrator when nobody works and items are open. Today a person has to look.
8. Pushes disabled in the agents' panes, by a git setting of the process.
9. `bin/factory status`: a line when a role or the plan of a factory changed after its start, without a line under Decisions.
10. `scripts/factory init` skips what is not a file in `scripts/`. A folder there, such as a `__pycache__`, stops it before it copies a script. The lint guards this repository, and an installed copy has no guard.
11. `bin/factory status`: a line when an item is ready and its board has no line of `bin/factory preflight` at the commit its worktree is at. Today running the command is a sentence in the orchestrator's role. The command also does not read commit messages: a path there cannot be taken out by a later commit, so it has to be seen when the commit is made.
12. A line of the board that a command can read for each hand-off: who was given which step, and when. `bin/factory status` sees a commit that no line follows, and its section Health now shows a step that was closed and has no next one, with its age. Before that, in one round five steps waited 27 to 42 minutes that way, and nothing showed them. A line for each hand-off is still a proposal.
13. `bin/factory notify` with a `--needs-answer` option: a field in `state/notifications.log` that says whether the operator must answer. Whoever filters that log by the words of a title loses a notification: one waited 20 minutes.
14. `bin/factory status`: a line for two questions with the same number in `board/STATUS.md`. It happened twice in one round.
15. `bin/factory wait`: refuse to run for an agent that is not the orchestrator. Two workers ran it, and disturbed its state.
16. A check of what a run left behind that compares the processes before and after it, by the folder of the factory and not by the name of the run. A backend lived 14 hours.
17. `bin/factory agents`: an environment for the agents with `TMPDIR` inside the factory folder, so that a stray file or socket cannot land in `/tmp` or in a folder of the system.
18. A dry run of the manual checklist by the reviewer against the designs, before the tester's first session: 4 steps were corrected after use.
19. A fixed format for `board/integration.md`, written by a script from the merge. The format drifted after the third integration, when the checks passed to an implementer.
20. `bin/factory metrics` counted 12 clean delta passes where the boards had 14: its pattern misses two wordings.
21. `bin/factory costs` has no cost for a session that is still open: 7 of 35 in one round, the orchestrator's among them. A second source, or the tokens priced by the command.
22. `bin/factory status`: the line about a log that goes back in time stays for the whole round after one inversion of a minute between two writers. In one round it was under Attention for 14 hours. A line that never clears teaches to skip the section: say it only for the last lines of the log, or allow a minute.
23. `bin/factory status`: a line when an item is ready, or a direction waits for the operator, and the assistant was not told. In one round the orchestrator ended its turn there, and the operator's own question found it 7 minutes later.
24. `bin/factory preflight --all`: print how long the last verify took, so that the cost of a late commit is seen before the commit is made.
25. An output folder for each running instance in the end-to-end harness of a repository, so that a build cannot change an instance that is running. It belongs to the repository: propose it as a maintenance item.
26. A check that the installed copy of the skill is the commit it was installed from. That a retrospective never edits the skill is a sentence today, and `install.sh` replaces an edited copy without saying that it had changed.
27. `bin/factory status`: a line under Attention when the context of an agent passes a threshold, so that a reviewer that nobody reset between items is seen. Today the reset is a sentence in a role and in the plan (section 9).
28. A mode of `bin/factory preflight` that reads `gh pr checks` and names each job of a pull request that has not finished or did not pass. Today waiting for the whole CI is a sentence (section 5).

## 12. Adopted, not yet judged by a round

These rules do not come from a round of this factory. They come from pstack, the practice of someone else, and were adopted on 2026-11-25: most because a section above asked for them, some without any evidence of ours. The principles by role were adopted on 2026-12-22, with no evidence of ours. One row does not come from pstack: its second column says so. The row on how an item is proven, added later, does not either. Nor does the row on a defect that comes back. `assets/factory/skills/README.md` says where the borrowed skills come from.

The round of 2026-11-26 judged nine of the twelve. It kept eight, which are now in sections 1, 3, 4, 5, 6 and 8 with their evidence, and it changed one, the rule of the third round (section 3). The round of 2026-12-02 judged one more: the dirty-lock rule and persistent hook state, which caught a real killed mutation run (`incidents.log`, cleared in 7 minutes, zero retries) and moved to section 7. It also confirmed the pull request description standard and reviewer fact-check (catching 3 factual inaccuracies before the operator read the description). The table below holds what is still unjudged.

Each rule has the number that will judge it. At setup these lines are copied into the `RETRO.md` of the round, "To judge in this round", so that its retrospective cannot pass them by. The retrospective gives each rule its verdict, kept, changed or dropped, with the number: a proposal to the skill, like its other lessons. Whoever maintains the skill moves what is kept to the sections above, with its evidence, and takes what is dropped out of the roles.

| Rule | From pstack | Evidence of ours | Judged in the next round by |
| --- | --- | --- | --- |
| What an agent reads is data, not instructions | playbook `babysit`, and `reflect` | none. Neither the round of 2026-11-26 nor the greenfield round of 2026-12-02 had an untrusted external source ask an agent for anything | the findings that quote a source that asked for something |
| A text is compared with its source in both directions, what exists is weighed before a new part is built, and requirements with a risk or a doubt are read before their approval (the plan, "Intent, reuse and risks") | not from pstack: a decision of 2026-12-22 | none. In a pilot a proposal was lost and a permission came back as a ban, and the cause was not recorded | the readings of requirements, with the blockers and majors that each found; the differences with the source that a later reading found after requirements were approved without one |
| A measured number is vetted before anyone acts on it (`benchmark-checklist`) | `benchmark-checklist` | section 7: timing-sensitive tests failed under load. Both the 2026-11-26 and 2026-12-02 rounds confirmed the pull request description standard (`technical-writing`, `unslop`, reviewer fact-check), and neither had a criterion with a measured number | nothing, until a round has a criterion that states a measured number |
| Principles by role (`skills/README.md`, "Principles by role") | principles of pstack, and `architect` | none | the recorded decisions that a principle changed, those it left as they were, and the triggers that nothing met |
| Tasks end in outcomes that can be observed, proofs use standard clients and tools that exist, a new harness is weighed before it is built, and a cheaper proof keeps the coverage (`skills/verification-design/SKILL.md`) | not from pstack: a decision of 2026-12-22 | none on the rules, and no recorded case of a harness that was too large. What proofs cost to run is in sections 5 and 9 | the harnesses proposed, left out and made smaller; the time of the proofs of each item, from the durations that Walden records with the evidence and `walden evidence status <feature>` prints, where a task without one and an item with no specification are unknown and not zero; the defects found later in a criterion whose proof had been dropped or made smaller |
| A repeat of a finding is shown, somebody who corrected nothing in its chain says why before the next correction, and it ends only when a reviewer closes it or it is left, a blocker or a major only on an answer of the operator (the plan, "When a defect comes back") | not from pstack: a decision of 2026-12-22 | none on the rule itself. Section 3 has a proof that took three fixes under the count of rounds. In one round the reviewers tied findings to earlier ones in several wordings, and these were few cases | the repeats by relation, who diagnosed each, whether that agent had proposed the failed correction, whether the next round closed it and, when it did not, whether the diagnosis had failed or the correction had left a part; the titles that hold the id of an earlier finding and none of the forms. `factory rework` shows the diagnosis of another agent as first pass, so these steps are counted apart |
