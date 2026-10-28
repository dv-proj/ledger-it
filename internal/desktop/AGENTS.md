# internal/desktop — Wails glue (composition root #2)

App/UI boundary rules. Global rules: root `AGENTS.md`.

## Package

- `app.go` — `Run(assets, icon)`, window, lifecycle, open/close DB. Exported `*App` methods are bound to JS and serve **only OS/window actions**: `OpenDB`, `CloseDB`, `CreateDB`, `CreateTestDB` (file dialogs), `Status`, `DialogSize`/`SaveDialogSize`, `ColumnWidths`/`SaveColumnWidths`, language (`Language`, `Languages`, `Messages`, `SetLanguage` — saves to `state.json` and restarts the app, `restart_*.go`), WAL mode (`WAL`, `SetWAL` in `wal.go` — saves `wal` to `state.json`, off by default; closes and reopens the current DB without restart, the old connection is closed first because `journal_mode` cannot be switched with two connections), export dialogs: `ChooseExportPath(defaultName, ext)` (save dialog, returns the path), `ChooseImportPath()` (open dialog, `*.json`) `DocumentsDir` (default folder, `paths.go`), `LastExportPath`/`SaveLastExportPath` (`exportPath` in `state.json`; its directory is the dialog default). Accounting data never goes through bindings: the export file is written by the server (`ExportService.Export`), the frontend sends only the path.
- Keep helpers unexported; bound methods return plain types (`map[string]int`, not a named map). After changing bindings run `task generate` (updates committed `frontend/wailsjs/`).
- `rpc.go` — `AssetServer.Handler`: `POST /rpc` → `http.Handler` of the open DB from `internal/server`; no DB → JSON-RPC `-32000`, `data.name = "NO_DB"`; other paths 404.
- `menu.go` — File (create, open, close, test DB, File → «Export and import» submenu: «Export transactions…» = `export:open` (export dialog), «Export chart of accounts…» = `chart-export:open`, «Import chart of accounts…» = `chart-import:open`, «Settings» submenu = DB settings + language + «WAL mode» checkbox, exit), Operations (`opGroups`, event `op:<id>`, ids = `frontend/src/operations.ts`), Dictionaries and Accounting (`*:open`), Reports (`reportItems`, `report:<id>` = `frontend/src/reports.ts`), Help («Command history» → `history:open`, sent even without a DB). Items emit only with an open DB (`emitIfOpen`). Tab icons `tab_icons.json` (embedded, shared with frontend).
- Menu and native dialog texts via `a.t(key)` from `internal/i18n` (no hard-coded text).
- `dialogs.go`, `appstate/` — `os.UserConfigDir()/ledger-it/state.json` (window geometry, `lastDb`, `language`, `wal`, `dialogs`, `columns`).
- `db:changed` with `DBStatus{path, error}` on every open/close; DB files `*.ledger`.
- Opening: `server.New(server.Config{DBPath, WAL, UILanguage})` (`UILanguage` = language for export headers); the old DB is closed only after the new one opened. Test DB: `BuildDemo` (set to `demo.BuildFile` in `main.go`). No validation or business rules here.

## Wails quirks (v2, Linux)

- Build needs `-tags webkit2_41` (Ubuntu 24.04+ has only webkit2gtk-4.1): `wails.json` `build:tags`, Taskfile `BUILD_TAGS`. Any `go build/test/vet` and golangci-lint of `internal/desktop` and root need cgo + `libgtk-3-dev libwebkit2gtk-4.1-dev`.
- `runtime.MenuUpdateApplicationMenu` is broken on Linux (new unattached bar, duplicated accelerators): never enable/disable items dynamically; make handlers no-op instead.
- `WindowSetPosition` on a hidden window is ignored on Linux — position after `WindowShow`.
- WSLg has no EWMH window manager: no window icon, unreliable positioning; check geometry on a real desktop.
- Wails calls `AssetServer.Handler` for non-GET requests (and unknown GETs) — hence `POST /rpc` without a port.
