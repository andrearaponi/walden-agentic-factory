---
name: principle-attack-the-premise
description: "Apply when two or more fixes that share one premise have failed the same gate. Write the premise down and test it directly before you write another fix that assumes it."
---

# Attack the Premise

When two or more fixes that share one premise have failed the same gate, suspect the premise, not the fixes.

- Write the premise down: the one sentence every failed fix assumed.
- Test it before the next fix. Find an observation that would come out differently if the premise were false, and make it. Look at how the failures are distributed, not only at how large they are.
- If the evidence contradicts the premise, look for what the failures share that it did not predict. If one part always lands on the losing side, change what puts it there instead of adding a mechanism that cleans up after it.

Do not start the next fix before the premise is written down and tested.

## In the factory

Here one failed correction is enough. Each defect that comes back needs the sentence and the check, or the search when a place was just missed, as PLAN.md, "When a defect comes back", says. The one who is asked writes the sentence and the check in the text that ends the step, or in the answer to the question. The fix stays with its owner: writing the premise down does not give you the worktree or the specification.
