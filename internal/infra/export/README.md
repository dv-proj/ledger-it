# internal/infra/export — писатели форматов выгрузки

Писатели реализуют `domain/export.Writer` (`Write(ctx, io.Writer, Source) error`) и о файлах не знают. Регистрация —
`exportWriters(uiLang)` в `internal/server`. Внешних зависимостей нет (только stdlib); `gen` не импортируется
(`json_guard_test.go` использует `gen` только в тесте).

## Общее

- **Source**: `Info` и `Dictionaries` — срезами (малы, держатся в памяти), операции — потоком
  `Transactions(ctx)` (`date, id`, проводки по `line_no`). Писатель проверяет `ctx.Err()` на каждой операции;
  память не зависит от числа проводок.
- **Sink** (`domain/export`) — единственное место с ФС (запись; чтение файла импорта — парный `export.Reader`, `osfs.Reader`, `memsink.Sink.ReadFile`): `osfs` (временный `<path>.tmp`, `Commit` = `Sync` + `rename`),
  `memsink` (буферы в памяти для тестов, учёт `Commit`/`Abort`). Zip-упаковку (`zip = true`) делает запрос
  (`app/queries`), писатель пишет в `zip.Writer` как в обычный `io.Writer`.
- **Translate** (`columns.go`) — `func(key) string` на язык UI: заголовки колонок `export.col.<колонка>`,
  листы и поля ODS `export.ods.*`. Значения справочников не переводятся. `Columns` — общий порядок колонок
  таблицы операций CSV и ODS (`OpCols`, `PostingFrom` — границы групп).
- `dictindex.go` — карты справочников для подстановки кодов и имён (CSV и ODS).

## JSON (`json.go`)

Документ собирается вручную: `info`, `dictionaries` — по одному `json.Marshal`, `transactions` — `Marshal` одной
операции на строку. DTO совпадают с protojson-именами `ledger.v1` (`json_guard_test.go`).

## CSV (`csv.go`)

stdlib `encoding/csv`: BOM вручную, `;`, CRLF, RFC 4180. Блок `# ключ;значение` (технические ключи `Info`),
пустая строка, заголовок на языке UI, строка на проводку (шапка операции повторяется; черновик — одна строка
с пустыми колонками проводки).

## ODS (`ods*.go`)

Собственный потоковый писатель ODF 1.2 поверх `archive/zip` + `encoding/xml` (экранирование).

- Пакет: `mimetype` первым через `CreateRaw` (Store, без дескриптора и extra-полей), `META-INF/manifest.xml`,
  `meta.xml` (генератор `Ledger It/<версия>`, дата, `LedgerIt.AppVersion|SchemaVersion|ExportFormatVersion`),
  `styles.xml` (стиль `Default`), `content.xml` (потоком), `settings.xml` (закреплённая первая строка каждого
  листа; пишется последним — список листов известен после `content.xml`).
- Порядок `content.xml`: автоматические стили (известны заранее: ширины колонок по типу, числа `N<scale>` для
  scale базовой валюты и commodity, дата, дата-время, булево, заголовок, формулы — серый курсив), проверки ввода,
  лист «Сведения», листы операций, листы справочников, `named-expressions`, `database-ranges` (автофильтры).
- «Сведения»: колонки «ключ (технический) — параметр (язык UI) — значение» по полям `Info`.
- Листы операций строятся по ходу потока: смена `period_id` закрывает лист. Имя — `YYYY-MM-DD — YYYY-MM-DD`;
  текущий период (открытый, содержащий дату `exported_at`, иначе первый открытый) — с префиксом
  `export.ods.sheet.current`; операции вне периодов — лист `export.ods.sheet.no_period`. При пределе строк
  (`MaxSheetRows` с заголовком; `WithRowLimit` для тестов) — продолжение `<имя> (2)`, операция не разрывается.
  Имена: ≤ 31 символа, `: \ / ? * [ ]` → `_`, уникальны без учёта регистра (повтор — суффикс ` (n)`).
- Строка на проводку, колонки `Columns`, шапка повторяется; черновик — одна строка. Значения: id и номера строк —
  `float` (0 → пусто), даты и моменты — `date` (`date-value` без пояса), суммы/количества — `float`
  с `office:value` = точная десятичная запись из `int64`, булевы — `boolean`. Пустые ячейки подряд сжимаются,
  хвостовые не пишутся.
- Справочники (`ods_dicts.go`): листы в порядке `accounts, commodities, counterparties, counterparty_kinds,
  warehouses, periods, transaction_kinds, operation_types, account_types, account_roles, period_statuses`; первая
  колонка — ключ, далее поля `.proto` (без остатков счёта); у перечислений — `code, name, sort_order` и доп.
  колонки таблицы по алфавиту. Заголовки — `export.ods.field.<поле>` (нет перевода — имя поля).
- Связи: именованные диапазоны `dict_<справочник>_<поле>` на колонки `id`/`code`, `name` (и
  `dict_counterparties_kind_id`); у перечислений ключ — `_code`. Проверки ввода `val_<справочник>_<поле>`
  (список из диапазона, пустое допустимо, ошибка — предупреждение) на ключевых колонках листа операций.
  Колонки-расшифровки `*_name` — формулы `of:=INDEX(dict_x_name;MATCH([.$C2];dict_x_code;0))` с кэшем
  `office:string-value`; вид контрагента — вложенная подстановка через `dict_counterparties_kind_id`. Формула
  пишется только при найденном ключе; коды и даты периода/счёта — значения. `table:use-regular-expressions="false"`
  — коды сравниваются буквально.

Ограничения:
- Память — O(число листов) (имена и размеры для автофильтров и `settings.xml`), не O(число проводок).
- Ширины колонок фиксированы по типу (поток не позволяет считать по содержимому).
- Имя продолжения длинного листа «Текущий …» (31 символ) обрезается, чтобы уместить ` (n)`.
- Закрепление строки — настройки вида LibreOffice (`settings.xml`); Excel их не читает.
- Проверка `content.xml` в тестах — well-formedness, структура и вычисление формул по диапазонам; валидатора
  ODF RelaxNG и LibreOffice в окружении сборки нет.
