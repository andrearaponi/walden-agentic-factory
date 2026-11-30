# Manual test checklist — <round>

The spec agent writes this file as `board/checklist.md` from the approved specifications, when the items are integrated. The tester follows it on the integrated build and records the result in `board/outcome.md`.

A step is something a person does and something they then see. For each item write two to five steps: the behaviour the item promises, its main failure case, and what an upgrade from the previous version looks like.

## Before starting

- **The verify skill:** <the path of the repository's verify skill, from PLAN.md, "Repositories"; or "none">. When there is one, the two lines marked "from it" point to its sections. Do not write its commands again here: a copy goes stale, and the skill was proven by running it.
- **The build under test:** <from it: the doctor. Without a verify skill: how to see which build is running, and the command that checks it after every restart>
- **Addresses and names:** <where the application answers; the names of its services>
- **How a session runs:** <one script file per item, with the steps of that item, run as one command; through the lock, when the application uses an exclusive resource. A tester that runs one script per item is done in minutes, and its outcome shows what every step printed>
- **Restarting:** <from it: the launch and the teardown. Without a verify skill: the exact command for each service. In both cases: what must never be run>
- **Test data:** <the projects, accounts and repositories to create; never the real ones. For an interface, the worst-case data that PLAN.md, "Repositories", names: the longest values, at each width>
- **Credentials and outside effects:** <what is approved, with its limits; what is left to the operator>
- **Left to the operator:** <the steps only a person can do, such as a desktop application or a credential>

## Right after the first start

- [ ] **1.** <a step that proves migrations and start-up went well>
  - **Expected:** <what is seen>

## <item> — <what it promises, in the words of a user>

- [ ] **1.** <what to do, with the exact command or the exact path through the interface>
  - **Expected:** <what is seen; the exact text of a message, when there is one>
  - <what the previous version did instead, when that helps to tell the difference>
- [ ] **2.** <the failure case>
  - **Expected:** <…>

## At the end

- [ ] Delete the test data. Put back every setting that was changed.
- [ ] Check that the environment is as it was, and is still the build under test.
- [ ] Report the steps that failed and what did not match.
