# Журнал решений

Формат: дата — вопрос — решение.

- 2026-10-27 — Путь модуля и `go_package` (в ТЗ `homeledger/...`). — Модуль репозитория `github.com/dv-proj/ledger-it`; `go_package = "github.com/dv-proj/ledger-it/gen/ledger/v1;ledgerv1"`.
- 2026-10-27 — Пользовательский интерфейс (в ТЗ «вне рамок»). — По требованию заказчика добавлен десктопный UI на Wails v2 + Vue 3, как в проекте own-money. UI работает только через тот же JSON-RPC API (`POST /rpc`), обработчик подключён как `AssetServer.Handler` Wails, без сетевого порта. Отдельный сервер `cmd/ledgerd` сохранён.
- 2026-10-27 — Где собирается `http.Handler` для двух точек входа. — Пакет `internal/server` (открытие БД, сборка app и адаптеров), используется `cmd/ledgerd` и `internal/desktop`.
- 2026-10-27 — Тестовая БД. — `internal/demo` выполняет сквозной сценарий ТЗ §9 через сгенерированные JSON-RPC клиенты; `ledgerd -demo -db <файл>` и пункт меню десктопа создают файл тестовой БД; `internal/e2e` проверяет ожидаемые числа.
- 2026-10-27 — TS-типы для фронтенда. — Генерируются `ts-proto` из тех же proto (через buf) в `frontend/src/api/gen` с сохранением snake_case имён (как в protojson `UseProtoNames`).
- 2026-10-27 — Сообщения коммитов. — Префикс ветки по правилу репозитория + формат ТЗ: `[001-init] stage N: <кратко>`.
- 2026-10-27 — Правила `buf lint`. — Категория `STANDARD` (в buf v1.75 `DEFAULT` помечена устаревшей, набор тот же) с исключениями `RPC_REQUEST_RESPONSE_UNIQUE`, `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME`: ТЗ переиспользует `Empty`, `IdRequest`, `TransactionResponse` в разных rpc.
- 2026-10-27 — Плагин `protoc-gen-go-jsonrpc` собирается в `bin/` (`go build -o bin/protoc-gen-go-jsonrpc ./cmd/protoc-gen-go-jsonrpc`) перед `buf generate`; `buf.gen.yaml` ссылается на `./bin/...`. Подключение ts-proto оставлено закомментированным до появления `frontend/`.
- 2026-10-27 — Формат `openrpc.json`. — OpenRPC 1.2.6; параметры by-name, `params[0].name`/`result.name` = имя proto-сообщения; `components.schemas` строятся из всех сообщений с комментариями полей; int64 описан как `string/int64` (так сервер выдаёт значения). Вывод детерминирован (структуры + сортировка ключей map).
- 2026-10-27 — Runtime JSON-RPC. — Прикладные коды -32001..-32016 и их имена объявлены в `internal/platform/jsonrpc/errors.go` (`NewAppError`); `api/jsonrpc` отображает доменные ошибки в них. Любая не-`*Error` ошибка обработчика → `-32603` (детали только в логе). Запрос без `jsonrpc:"2.0"`/со строковым `method` не строка → `-32600` отвечается и для запросов без `id`. Пакет обрабатывается последовательно. `GET /rpc` → 405.
- 2026-10-27 — Время. — `shared.DateTime` + `shared.Clock` (`SystemClock`, `FixedClock`) добавлены на этапе 0; `System.Version.schema_version` = 0 до этапа 1; версия сборки передаётся через `server.Config.Version` (`-ldflags -X main.version=…`).
- 2026-10-27 — `archtest` проверяет транзитивные зависимости (`go list -deps`) каждого пакета слоя; для domain дополнительно запрещены `internal/{app,infra,api,platform}` и `net/http`.
