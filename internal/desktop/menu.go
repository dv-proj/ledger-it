package desktop

import (
	_ "embed"
	"encoding/json"
	goruntime "runtime"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// События меню, на которые реагирует фронтенд (App.vue).
const (
	EventSettings       = "settings:open"
	EventAbout          = "about:open"
	EventCommodities    = "commodities:open"
	EventWarehouses     = "warehouses:open"
	EventCounterparties = "counterparties:open"
	EventKinds          = "kinds:open"
	EventPrices         = "prices:open"
	EventPeriods        = "periods:open"
	// Диалог операции: "op:<id>" (id — как в frontend/src/operations.ts); "op:manual" — ручная операция.
	// Отчёт: "report:<id>" (id — как в frontend/src/reports.ts).
	eventOpPrefix     = "op:"
	eventReportPrefix = "report:"
)

// menuItem — пункт меню, открывающий диалог операции или отчёт: id события и подпись.
type menuItem struct{ id, text string }

// opGroups — подменю «Операции»: заголовок группы и её операции.
var opGroups = []struct {
	title string
	items []menuItem
}{
	{"Деньги", []menuItem{
		{"opening_balance", "Начальный остаток…"}, {"salary", "Зарплата…"}, {"income", "Прочий доход…"},
		{"transfer", "Перевод между счетами…"}, {"exchange", "Конвертация валют…"},
	}},
	{"Долги", []menuItem{
		{"debt_give", "Дал в долг…"}, {"debt_collect", "Мне вернули долг…"}, {"debt_take", "Взял в долг…"},
		{"debt_repay", "Вернул долг…"}, {"debt_write_off", "Списание долга…"},
	}},
	{"Вклады", []menuItem{
		{"deposit_put", "Пополнение вклада…"}, {"deposit_withdraw", "Снятие со вклада…"}, {"deposit_interest", "Проценты по вкладу…"},
	}},
	{"Кредиты", []menuItem{
		{"loan_receive", "Получение кредита…"}, {"loan_payment", "Платёж по кредиту…"}, {"loan_accrue_interest", "Начисление процентов…"},
	}},
	{"Запасы", []menuItem{
		{"purchase", "Покупка…"}, {"consume", "Списание…"}, {"stock_transfer", "Перемещение между складами…"},
		{"sale", "Продажа имущества…"}, {"inventory_adjust", "Инвентаризация…"},
	}},
	{"Переоценка", []menuItem{{"revalue", "Переоценка счёта…"}, {"revalue_all", "Переоценка всех счетов…"}}},
}

// reportItems — меню «Отчёты».
var reportItems = []menuItem{
	{"balances", "Остатки"}, {"trial_balance", "Оборотно-сальдовая ведомость"}, {"account_ledger", "Карточка счёта"},
	{"stock", "Запасы"}, {"consumption", "Потребление"}, {"income_expense", "Доходы и расходы"},
	{"by_counterparty", "По контрагентам"}, {"net_worth", "Чистая стоимость"},
}

// tabIconsJSON — символы Unicode перед названиями вкладок и пунктов меню, которые их открывают (id вкладки →
// символ). Единственный источник: этот же файл импортирует фронтенд (frontend/src/tabIcons.ts). Id вкладки —
// имя события открытия без суффикса ":open".
//
//go:embed tab_icons.json
var tabIconsJSON []byte

// tabIcons разбирает tabIconsJSON.
var tabIcons = func() map[string]string {
	var m map[string]string
	if err := json.Unmarshal(tabIconsJSON, &m); err != nil {
		panic("tab_icons.json: " + err.Error())
	}

	return m
}()

// buildMenu строит меню окна. Пункты не включаются и не отключаются динамически (см. notify): обработчики
// без открытой БД ничего не делают.
func (a *App) buildMenu() *menu.Menu {
	root := menu.NewMenu()
	isMac := goruntime.GOOS == "darwin"

	if isMac {
		root.Append(menu.AppMenu())
	}

	file := root.AddSubmenu(textMenuFile)
	file.AddText(textMenuCreate, keys.CmdOrCtrl("n"), func(*menu.CallbackData) { a.CreateDB() })
	file.AddText(textMenuOpen, keys.CmdOrCtrl("o"), func(*menu.CallbackData) { a.OpenDB() })
	file.AddText(textMenuClose, keys.CmdOrCtrl("w"), func(*menu.CallbackData) { a.CloseDB() })
	file.AddSeparator()
	file.AddText(textMenuSettings, keys.CmdOrCtrl(","), func(*menu.CallbackData) { a.emitIfOpen(EventSettings) })
	file.AddSeparator()
	file.AddText(textMenuCreateTest, nil, func(*menu.CallbackData) { a.CreateTestDB() })

	if !isMac {
		file.AddSeparator()
		file.AddText(textMenuQuit, keys.CmdOrCtrl("q"), func(*menu.CallbackData) { runtime.Quit(a.ctx) })
	}

	if isMac {
		root.Append(menu.EditMenu())
	}

	ops := root.AddSubmenu(textMenuOps)
	ops.AddText(textMenuManual, nil, func(*menu.CallbackData) { a.emitIfOpen(eventOpPrefix + "manual") })

	for _, g := range opGroups {
		ops.AddSeparator()

		sub := ops.AddSubmenu(g.title)
		for _, it := range g.items {
			sub.AddText(it.text, nil, func(*menu.CallbackData) { a.emitIfOpen(eventOpPrefix + it.id) })
		}
	}

	dicts := root.AddSubmenu(textMenuDicts)
	a.addEventItem(dicts, textMenuCommodities, EventCommodities)
	a.addEventItem(dicts, textMenuWarehouses, EventWarehouses)
	a.addEventItem(dicts, textMenuCounterparties, EventCounterparties)
	dicts.AddSeparator()
	a.addEventItem(dicts, textMenuKinds, EventKinds)

	acct := root.AddSubmenu(textMenuAccounting)
	a.addEventItem(acct, textMenuPrices, EventPrices)
	a.addEventItem(acct, textMenuPeriods, EventPeriods)

	reports := root.AddSubmenu(textMenuReports)
	for _, it := range reportItems {
		reports.AddText(it.text, nil, func(*menu.CallbackData) { a.emitIfOpen(eventReportPrefix + it.id) })
	}

	help := root.AddSubmenu(textMenuHelp)
	help.AddText(textMenuAbout, nil, func(*menu.CallbackData) { runtime.EventsEmit(a.ctx, EventAbout) })

	return root
}

// emitIfOpen посылает фронтенду событие event; без открытой БД ничего не делает.
// Для будущих пунктов меню, открывающих вкладки (frontend App.vue, tabEvents).
func (a *App) emitIfOpen(event string) {
	a.mu.Lock()
	opened := a.handler != nil
	a.mu.Unlock()

	if opened {
		runtime.EventsEmit(a.ctx, event)
	}
}

// addEventItem добавляет в подменю sub пункт с подписью text, который просит фронтенд открыть вкладку
// (событие event) — только при открытой БД.
func (a *App) addEventItem(sub *menu.Menu, text, event string) {
	sub.AddText(tabIcons[strings.TrimSuffix(event, ":open")]+" "+text, nil, func(*menu.CallbackData) { a.emitIfOpen(event) })
}
