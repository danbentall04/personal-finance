---
name: checkpoint
description: Start or finish a Phase 1 checkpoint or slice, such as 1.5 or slice 2. Use when the developer asks to start the next checkpoint, says a checkpoint is done, or asks to update the plan, status or docs after one.
argument-hint: "start|finish [checkpoint, such as 1.5]"
---

# Start or finish a checkpoint

Arguments: `$ARGUMENTS`. The first word is `start` or `finish`. If the checkpoint isn't given, use the current one from the status line in [docs/phase-1-plan.md](../../../docs/phase-1-plan.md). If the mode isn't clear, ask.

The developer runs every Git command that changes history (commits, pushes and merges). Give them the commands instead of running them. Creating a branch for them is fine when they ask for it.

## Start

1. Check that the previous checkpoint is finished: its tasks are ticked, CI passed and the developer did any browser check. If not, say what's missing and stop.
2. Read the checkpoint's section of the plan, and the sections of [docs/design.md](../../../docs/design.md) it depends on. For a new slice, also read its "Before starting" notes and the open questions it names.
3. If the checkpoint is only outlined, write a detailed plan first: tables, Go packages, routes, pages, tests and docs. Show it to the developer.
4. List every choice that isn't confirmed yet, with a recommendation for each. **Don't write code until the developer confirms them.**
5. Record the confirmed choices and the date in the plan, in a table at the top of the checkpoint, like the one in 1.5. If they change how the system works, update the design too.
6. Give the branch commands. Each slice's branch is in the plan's overview table. Start each branch from `main` once the previous checkpoint is merged, unless the plan says otherwise. Check `git log main` and the open pull requests before choosing the starting point.

## Finish

Only do this after the work is built and tested.

1. **Checks:** run `.\scripts\check.ps1` and report the result. Don't continue if anything fails.
2. **Done when:** go through the checkpoint's "Done when" line, and each task, one at a time. Say how each was checked, for example by a named test, a command or the developer's browser check. Don't tick anything that wasn't checked. List anything that still needs the developer, such as a browser check or CI.
3. **Plan:** in [docs/phase-1-plan.md](../../../docs/phase-1-plan.md), tick the finished tasks and update the status line at the top. If the work showed that a later checkpoint needs changing, update it and point out the change.
4. **Design:** if behaviour, the data model, the API or an open question changed, update [docs/design.md](../../../docs/design.md). If an important decision was made, add a record to [docs/decisions/](../../../docs/decisions/README.md) by following its README.
5. **Rails guide:** for each new concept with a useful Rails or MySQL equivalent, add it to [docs/rails-to-go.md](../../../docs/rails-to-go.md). Only include accurate comparisons, and use repo links.
6. **CLAUDE.md:** update the **Status** section. Update the commands table and rules if they changed. Keep the README's setup steps in line with the commands.
7. **Commit:** list the changed files and check that none contain secrets or real financial data. Then give the developer the commit and push commands. The commit message must end with:

   ```text
   Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
   ```

8. **Next:** say what's left before the next checkpoint can start, such as CI passing or merging a pull request. Don't start the next checkpoint without the developer's agreement.

Mark a checkpoint as finished only after CI passes and any browser check is done. Until then, the status says it's built but waiting for those.
