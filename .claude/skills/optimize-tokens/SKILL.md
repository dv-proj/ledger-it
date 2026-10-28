---
name: optimize-tokens
description: Use when the user asks to reduce token usage of ledger-it agent work, audit or slim AGENTS.md/CLAUDE.md/README/skills, or after a large feature when instruction files may have grown, duplicated or gone stale.
---

# Token-usage optimization (ledger-it)

Goal: an agent loads the minimum always-on text and finds the rest on demand. Always-on = root `CLAUDE.md` → `AGENTS.md`, skill `description` lines, `MEMORY.md`. On demand = nested `CLAUDE.md`→`AGENTS.md` (loaded when files in that dir are touched), layer `README.md`, skill bodies.

1. **Measure.** `bash .claude/skills/optimize-tokens/measure.sh` — sizes (bytes, ≈tokens) of always-on and on-demand files, largest source/test files, and stale references. Targets: root `AGENTS.md` ≤ 8 KB, each nested `AGENTS.md` ≤ 8 KB, each layer README ≤ 10 KB, skill description ≤ 300 chars.
2. **Place each rule at its lowest scope.** Rule used in every task → root `AGENTS.md`; only in one layer → that layer's `AGENTS.md` (behaviour rules) or `README.md` (domain knowledge); step-by-step procedure → a skill. Root keeps a "Need → Read" table pointing to READMEs. A nested `AGENTS.md` needs a sibling `CLAUDE.md` with `@AGENTS.md` for Claude Code to load it.
3. **Remove duplication and history.** One fact in one place; others link to it. Docs describe the current state only — no dates, "was/became", superseded decisions. Delete what the code or `.proto` comments already state (schema → `migrations/*.sql`, method list → `gen/openrpc.json`, expected e2e numbers → `internal/e2e`).
4. **Fix stale text.** Check every file/function/flag named in instruction files still exists (`grep`/`ls`); contradictions between files are worse than missing text.
5. **Prefer English for agent-facing docs** (Cyrillic costs ~2–3× more tokens); user-facing texts stay as required (`README.ru_ru.md`, locales, Go comments per file).
6. **Keep big/generated files out of reach.** `.claude/settings.json` `permissions.deny` `Read(...)` for generated code, lock files, binaries, build output, DB files; add new generated paths there.
7. **Compact command output.** `task test:q`, `lint:q`, `build:q`, `fe:check:q`, `check:q`; add a `:q` variant for any new noisy task and a rule for its raw command to `compact-hook.py` (PreToolUse hook in `.claude/settings.json`, bypass `# full-output`).
8. **Verify** nothing referenced was lost: `grep -rn` for removed file names, run `measure.sh` again, report before/after sizes to the user. Do not touch code while doing this; commit only doc/skill paths.
