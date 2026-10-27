// Единственный словарь интерфейса (русский). Ключ → текст; {имя} подставляется параметром t(key, {имя: …}).
// Новый текст добавляется сюда, в компонентах пользовательский текст не пишется.
export const ru: Record<string, string> = {
  'app.title': 'HomeLedger',

  'dialog.ok': 'OK',
  'dialog.cancel': 'Отмена',
  'dialog.close': 'Закрыть',
  'dialog.yes': 'Да',
  'dialog.no': 'Нет',

  'table.resizeHint': 'Потяните, чтобы изменить ширину; двойной щелчок — сбросить',

  'toolbar.about': 'О программе',
  'toolbar.refresh': 'Обновить',
  'ledger.untitled': 'Без названия',

  'welcome.noDb': 'База данных не открыта. Создайте новую или откройте существующую.',
  'welcome.openDb': 'Открыть базу…',
  'welcome.createDb': 'Создать базу…',
  'welcome.createTestDb': 'Создать тестовую базу…',

  'tabs.accounts': 'Счета',
  'tabs.operations': 'Операции',
  'tabs.commodities': 'Единицы учёта',
  'tabs.counterparties': 'Контрагенты',
  'tabs.reports': 'Отчёты',
  'tabs.close': 'Закрыть вкладку',
  'tabs.placeholder': 'Раздел «{name}» появится в следующих версиях.',

  'about.title': 'О программе',
  'about.text': 'HomeLedger — домашняя бухгалтерия.',
  'about.version': 'Версия: {version}',
  'about.schema': 'Версия схемы БД: {schema}',

  'status.noDb': 'База не открыта',
  'status.schema': 'Схема БД: {schema}',

  'picker.search': 'Поиск…',
  'picker.empty': 'Ничего не найдено',
  'picker.none': '— не задано —',

  'account.topLevel': '— верхний уровень —',
  'account.choose': 'Выберите счёт…',
  'account.groupHint': 'Счёт-группу выбрать нельзя',

  'amount.invalid': 'Сумма не разобрана',
  'date.invalid': 'Дата не разобрана',

  'error.unknown': 'Неизвестная ошибка',
  'error.NOT_FOUND': 'Объект не найден.',
  'error.VALIDATION': 'Некорректные данные.',
  'error.PERIOD_CLOSED': 'Период закрыт.',
  'error.UNBALANCED': 'Операция не сбалансирована.',
  'error.INSUFFICIENT_QTY': 'Недостаточное количество.',
  'error.NO_PRICE': 'Нет цены или курса.',
  'error.CONFLICT': 'Конфликт данных.',
  'error.NOT_INITIALIZED': 'База данных не инициализирована.',
  'error.OVERFLOW': 'Переполнение числа.',
  'error.ACCOUNT_CLOSED': 'Счёт закрыт.',
  'error.PERIOD_CLOSING': 'Период закрывается.',
  'error.IMMUTABLE': 'Объект нельзя изменить.',
  'error.COMMODITY_MISMATCH': 'Единицы учёта не совпадают.',
  'error.INVALID_CODE': 'Некорректный код.',
  'error.INVALID_SEPARATOR': 'Некорректный разделитель.',
  'error.TREE_CONFLICT': 'Нарушена структура дерева.',
  'error.rpc.-32700': 'Ответ сервера не разобран.',
  'error.rpc.-32601': 'Метод API не найден.',
  'error.rpc.-32602': 'Некорректные параметры запроса.',
  'error.rpc.-32603': 'Внутренняя ошибка.',
  'error.NO_DB': 'База данных не открыта.',
  'error.network': 'Не удалось связаться с сервером: {message}',
}
