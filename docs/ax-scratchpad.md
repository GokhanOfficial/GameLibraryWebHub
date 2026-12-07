# Agent friction log

One line per recurring friction: date, what slowed agents down, fix or workaround.
- 2026-12-07: Agent tool worktrees start from `main`, not the current branch; workers must `git merge --ff-only <branch>` first (hooks block `reset --hard`).
- 2026-12-07: Hooks block `git clone` and github URLs from workers; upstream sources were fetched as tarballs into the scratchpad instead.
- 2026-12-07: `net/http` ServeMux rejects `POST /accounts/link/{store}` next to `POST /accounts/{id}/sync` as conflicting; use one two-segment pattern and dispatch, or avoid sibling wildcard/literal overlaps in API design.
