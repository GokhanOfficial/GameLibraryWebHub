# Agent friction log

One line per recurring friction: date, what slowed agents down, fix or workaround.
- 2026-12-07: Agent tool worktrees start from `main`, not the current branch; workers must `git merge --ff-only <branch>` first (hooks block `reset --hard`).
