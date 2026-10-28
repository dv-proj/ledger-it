---
name: run-checks
description: Use to run the stage acceptance sequence of ledger-it (codegen with no diff, proto lint, build, vet, compact tests) before finishing a stage or a commit, or when the user asks to check the project.
---

# Stage acceptance checks (ledger-it)

Run from the repository root. Shortcut: `task check:q` runs steps 1–5 and stops at the first failing step with a short excerpt. Agents use the compact variants so only failures and a summary reach the context (`AGENTS.md` → Commands).

1. Codegen is reproducible — committed output must not change:
   `task gen && git diff --exit-code gen frontend/src/api/gen`
   If the diff is not empty, the generated code was stale: commit the regenerated files together with the `.proto` change. Never edit generated files by hand.
2. Proto lint: `task lint:proto` (buf lint).
3. Build: `go build ./...`
4. Vet: `go vet ./...`
5. Tests, compact: `task test:q`
   Prints only failing tests and `пакетов ok: N, код выхода: 0`. To debug one failure, rerun just it with full output: `go test ./internal/<pkg> -run '^TestName$' -v`.
6. Optional, not a stage gate: `task lint:q` (golangci-lint, compact). Do not spend long on cosmetic lint issues.

Report: the stage passes only when steps 1–5 all exit 0. On failure, report the first failing step, the failing test or file:line, and stop; do not commit.

Note: the `internal/desktop` package needs cgo and the GTK/WebKit dev packages; build tag `webkit2_41` is set by `GOFLAGS` in `.claude/settings.json` and in the Taskfile. If `go build ./...` fails only in `internal/desktop` with missing `gtk`/`webkit` headers, say so instead of changing code.
