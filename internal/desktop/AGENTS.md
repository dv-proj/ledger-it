# internal/desktop — Wails glue (composition root #2)

Правила границы приложение/UI. Общие правила — в корневом `AGENTS.md`; решения — в `docs/DECISIONS.md`.

## Состав пакета

- `app.go` — `Run(assets, icon)`, параметры окна, жизненный цикл, открытие/закрытие БД. Экспортируемые методы `*App` привязываются к JS и нужны **только для действий ОС и окна**: `OpenDB`, `CloseDB`, `CreateDB`, `CreateTestDB` (файловые диалоги), `Status`, `DialogSize`/`SaveDialogSize`, `ColumnWidths`/`SaveColumnWidths`. Данные учёта через привязки не ходят — только через JSON-RPC.
- `rpc.go` — `AssetServer.Handler`: `POST /rpc` передаётся `http.Handler` из `internal/server` открытой БД; без БД — ошибка JSON-RPC `-32000`, `error.data.name = "NO_DB"`; остальные пути — 404.
- `menu.go` — меню «Файл» (создать, открыть, закрыть, тестовая база, настройки, выход), «Операции» (подменю по группам `opGroups`, событие `op:<id>`; id совпадают с `frontend/src/operations.ts`), «Справочники» и «Учёт» (события `*:open`), «Отчёты» (`reportItems`, событие `report:<id>`; id как в `frontend/src/reports.ts`), «Помощь» («История команд» — событие `history:open`, шлётся и без открытой БД; окно `frontend/src/HistoryWindow.vue`, журнал `frontend/src/rpcLog.ts`). Пункты шлют события только при открытой БД (`emitIfOpen`). Символы вкладок — `tab_icons.json` (embed; его же импортирует фронтенд).
- `texts.go` — русские тексты меню и нативных диалогов (интерфейс только русский); тексты окна — `frontend/src/locales/ru.ts`.
- `dialogs.go` — размеры диалогов и ширины столбцов в `state.json`; `appstate/` — JSON-состояние в `os.UserConfigDir()/ledger-it/state.json` (геометрия окна, `lastDb`, `dialogs`, `columns`).
- Только экспортируемые методы `*desktop.App` привязываются: вспомогательные держите неэкспортируемыми. Привязанные методы возвращают простые типы (`map[string]int`, не именованный map). После изменения привязок — `task generate` (обновляет закоммиченный `frontend/wailsjs/`).
- `db:changed` с `DBStatus{path, error}` шлётся при каждом открытии/закрытии БД; файлы БД — `*.ledger`.
- Тестовая БД: `BuildDemo` (тип `DemoBuilder`) — переменная пакета, `main.go` подставит `internal/demo`. Пока nil → «не реализовано».
- Открытие БД: `server.New(server.Config{DBPath})`; старая БД закрывается только после успешного открытия новой. Валидация и бизнес-правила — в API, здесь их нет.

## Wails quirks (v2, Linux)

- Сборка требует `-tags webkit2_41` (Ubuntu 24.04+ — только webkit2gtk-4.1): в `wails.json` `build:tags` и в Taskfile `BUILD_TAGS`. Любые `go build/test/vet` и golangci-lint для `internal/desktop` и корня требуют cgo + `libgtk-3-dev libwebkit2gtk-4.1-dev`.
- `runtime.MenuUpdateApplicationMenu` на Linux сломан (создаёт новую панель, не прикрепляя её, и дублирует горячие клавиши): не включайте/отключайте пункты динамически, делайте обработчики no-op.
- `WindowSetPosition` для скрытого окна на Linux игнорируется, поэтому позиция ставится после `WindowShow`.
- В WSLg нет EWMH-менеджера окон: иконка окна не видна, позиционирование ненадёжно; геометрию проверяйте на реальном рабочем столе.
- Wails вызывает `AssetServer.Handler` для не-GET запросов (и GET, которых нет среди ресурсов) — поэтому API работает как `POST /rpc` без сетевого порта.
