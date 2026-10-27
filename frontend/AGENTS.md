# frontend — Vue 3 / TypeScript (Vite)

Правила UI. Общие правила — в корневом `AGENTS.md`; предметные правила экранов — в `tasks/TZ.md`.

## Layout

- `wailsjs/` генерируется (`task generate`) и коммитится; `src/api/gen` генерируется `task gen` (ts-proto) — читайте `api/proto/ledger/v1/*.proto`, а не его; `src/api/index.ts` — клиент API. `dist/gitkeep` должен остаться (нужен `go:embed`; Vite воссоздаёт его из `public/gitkeep`).
- Главное окно (`App.vue`): тулбар, область вкладок и `StatusBar.vue` (путь к БД, версия схемы из `System.Version`, текущая дата). Реестр вкладок: постоянные (`fixedTabs`) и закрываемые, которые открываются событиями меню `*:open` (`tabEvents`: событие → id вкладки). Экран данных подключается в реестр вместо `PlaceholderTab.vue`. События окна: `db:changed` (обновляет `status`, растёт `revision` — вкладки по нему перечитывают данные), `about:open`.
- Размеры диалогов: `BaseDialog` с `name` меняется мышью; размер хранится в `state.json` (`DialogSize`/`SaveDialogSize`). Ширины столбцов: директива `vColWidths` (`src/columns.ts`, `<table v-col-widths="'имя'">` + `<th data-col="ключ">`), двойной щелчок по ручке сбрасывает. Новая таблица — уникальное имя и ключи колонок. Директива регистрируется глобально в `main.ts`.
- Стили: `style.css` (общие), `refTab.css` (общий вид вкладок со списком: панель кнопок, таблица со строкой-выбором).
- Только русский: единый словарь `src/locales/ru.ts` через `t('ключ', {имя: значение})` (`src/i18n.ts`). **Пользовательский текст в компонентах не пишется**; новый текст — ключ в `ru.ts`.

## API calls

- Любое чтение и изменение данных — через API: собрать ввод, упаковать в запрос, вызвать, показать ответ или ошибку. Вызывать только через `src/api/index.ts`: `systemApi` и т. д. строятся `client(XxxServiceDefinition)` по сгенерированным описаниям сервисов, поэтому новый rpc появляется автоматически (`systemApi.version()`; запрос без полей можно не передавать). Метод JSON-RPC: `<Service без "Service">.<Rpc>`; params — объект с snake_case-именами полей. Ошибка вызова — `ApiError` (`code`, `name` из `error.data.name`, `message`); текст для пользователя — `errorText(e)` (перевод по имени ошибки `error.<NAME>`, иначе по коду `error.rpc.<code>`, иначе сообщение сервера). Не вызывайте `fetch` из компонентов и не добавляйте методы данных в привязки Wails.
- **Вся валидация — на стороне API.** Упаковывайте введённое и отправляйте; не блокируйте вызов своими проверками (никаких `required`/`maxlength`/предпроверок перед `api.*`). Отбрасываются только полностью пустые строки таблиц. Клиентские вычисления — лишь подсказки.
- int64 в TS — `string` (`forceLong=string`, docs/DECISIONS.md): не превращайте в `number`, арифметика — `BigInt` в `format.ts`. Даты — число YYYYMMDD, момент времени — int64 YYYYMMDDhhmmss.

## Суммы и количества

- API оперирует целыми минимальными единицами; число знаков (`scale`) задаёт единица учёта (commodity) счёта. Перевод «минимальные единицы ↔ десятичный текст» — только в `src/format.ts` (`formatAmount`, `amountToInput`, `parseAmount`, BigInt, без float). `AmountField.vue` (`v-model` — строка минимальных единиц, `scale` — обязательное свойство) показывает и принимает десятичный текст; в `v-model` попадает только разобранное значение.

## Dialogs

- **Каждый диалог использует `src/BaseDialog.vue`**; модальное окно с нуля не строится. Шаблон даёт оверлей, заголовок (`title`), кнопки «OK»/«Отмена», блок ошибки (`error`) и состояние `busy`. `ok` — только Ctrl+Enter (Cmd+Enter на macOS) или кнопка; обычный Enter форму не отправляет. Escape → `cancel`. Свойства: `okLabel`, `secondaryLabel` (Shift+Enter → `secondary`), `wide`, `full`, `closeOnly`, `name` (изменяемый размер с запоминанием), `icon` (id вкладки).
- Компонент диалога (`XxxDialog.vue`) оборачивает `<BaseDialog>` и кладёт в слот пары `label` + поле (двухколоночная сетка; составное поле — в обёртке `<div>`). Обрабатывает `@ok` (вызов API через `src/api`; сбой показывает `errorText(e)` в `error`) и `@cancel`, эмитит `close`.
- Подтверждения (удаление и т. п.) — `ConfirmDialog.vue`.
- Выпадающий список внутри диалога выводится в `body` (Teleport) и не пропускает Escape к обработчику диалога.

## Unified input controls

Один и тот же вид данных вводится одним и тем же компонентом — в диалогах и таблицах; сырые `<input>`/`<select>` для них не используются:

- счёт — `AccountPicker.vue` (выпадающее дерево: `display_code` + `name`, единица учёта; `accounts` — готовый список в порядке дерева с `depth`; `topLevelId`, `noneLabel`, `compact`, `selectable: false` для счетов-групп; `v-model` — id как строка);
- плоский справочник — `ListPicker.vue` (основа для пикеров единиц учёта, контрагентов и т. п.);
- флаг — `FlagField.vue` (`v-model` boolean, `label`);
- сумма/количество — `AmountField.vue` (см. выше);
- дата — `DateField.vue` на `PatternInput.vue` (шаблон `DD.MM.YYYY` — `datefmt.ts`; `v-model` — YYYYMMDD, 0 — пусто; цифры набираются без разделителей, ↑/↓ меняют часть под кареткой, Tab/Shift+Tab — `focusNext` из `focusNav.ts`). Нативные `<input type="date">`, `toLocaleString` и жёсткие форматы для пользовательских дат запрещены.

Новый вид значения, встречающийся больше чем в одном месте, сначала получает свой `XxxField.vue`. (Быстрое добавление элемента справочника из пикера из own-money здесь пока не перенесено.)

## Screens (passes 2-3)

- **Вкладки** (`App.vue`): постоянные «План счетов» (`AccountsTab`) и «Журнал операций» (`TransactionsTab`); закрываемые открываются событиями меню `*:open` (`tabEvents`): `commodities|warehouses|counterparties` (`DictTab` + `DictDialog`, одна пара на три справочника), `kinds` (`KindsTab`, только чтение), `prices` (`PricesTab`, `PriceDialog`, `ConvertDialog`), `periods` (`PeriodsTab`, `PeriodDialog`, `ClosePeriodDialog`), `report:<id>` → вкладка `report-<id>` (`ReportTab`). Диалоги операций открываются событиями `op:<id>` (`op:manual` — ручная операция). Символы вкладок — `internal/desktop/tab_icons.json` (общий с Go).
- **Инициализация:** после открытия БД `App.vue` проверяет `Account.Tree`; `NOT_INITIALIZED` → `InitDialog` (`System.Init`). Настройки: `SettingsDialog` (`Settings.*`, шаблоны автосчетов), событие `settings:open`.
- **Журнал:** `Transaction.List` (фильтры, страницы по 50, проводки раскрываются), просмотр (`TransactionViewDialog`), правка шапки, сторно, удаление (`ConfirmDialog`), ручная операция (`ManualTransactionDialog`: таблица проводок со знаком qty и необязательной value).
- **Бизнес-операции управляются данными:** `operations.ts` описывает каждую операцию `OperationService` (метод, поля, таблица строк), `OperationDialog.vue` строит по описанию форму и запрос; общие поля (`OpBaseBlock`: дата, контрагент, описание, «Только рассчитать» = `dry_run`), ключ идемпотентности создаётся при открытии диалога, результат (проводки и warnings) — `OperationResult`. Новая операция = запись в `operations.ts` + ключи `op.*` в `ru.ts` + пункт в `opGroups` (`internal/desktop/menu.go`). Пустые идентификаторы в форме — `''`, в запрос уходят как `'0'`; необязательная оценка (`value`) при пустом поле не передаётся.
- **Отчёты управляются данными:** `reports.ts` (параметры, вызов, колонки, итоги) + `ReportTab.vue`; новый отчёт = запись в `reports.ts`, ключи `report.*` и пункт в `reportItems` (`menu.go`).
- **Справочники-кэш:** `api/cache.ts` (`commodities`, `warehouses`, `counterparties`, `accounts`, `settings`, `kinds(table)`) с `changedBy`; поиск названий по id и отбор счетов для `AccountPicker` по роли/типу/commodity — `lookup.ts` (`filteredAccounts`, `accountCode`, `qtyText`, `valueText`). Вкладки вызывают `loadAll()` при открытии.
- Количество по счёту форматируется по scale commodity счёта, стоимость (`value`) — по scale базовой валюты (`baseScale()` из настройки `base_commodity_id`).
- Ошибки: `errorText` добавляет поле из `error.data.details.field`; `NOT_IMPLEMENTED` (метод контракта ещё не реализован на сервере) переводится в `ru.ts`.
