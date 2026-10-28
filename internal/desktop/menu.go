package desktop

import (
	_ "embed"
	"encoding/json"
	goruntime "runtime"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

// События меню, на которые реагирует фронтенд (App.vue).
const (
	EventSettings          = "settings:open"
	EventAbout             = "about:open"
	EventHistory           = "history:open"
	EventExport            = "export:open"
	EventChartExport       = "chart-export:open"
	EventChartImport       = "chart-import:open"
	EventCommodities       = "commodities:open"
	EventWarehouses        = "warehouses:open"
	EventCounterparties    = "counterparties:open"
	EventCounterpartyKinds = "counterpartyKinds:open"
	EventKinds             = "kinds:open"
	EventPrices            = "prices:open"
	EventPeriods           = "periods:open"
	// Диалог операции: "op:<id>" (id — как в frontend/src/operations.ts); "op:manual" — ручная операция.
	// Отчёт: "report:<id>" (id — как в frontend/src/reports.ts).
	eventOpPrefix     = "op:"
	eventReportPrefix = "report:"
)

// menuItem — пункт меню, открывающий диалог операции или отчёт: id события и ключ перевода подписи.
type menuItem struct{ id, key string }

// opItem — пункт операции: подпись — перевод «op.<id>» с многоточием.
func opItem(id string) menuItem { return menuItem{id, "op." + id} }

// opGroups — подменю «Операции»: ключ заголовка группы и её операции.
var opGroups = []struct {
	titleKey string
	items    []menuItem
}{
	{"menu.group.money", []menuItem{opItem("opening_balance"), opItem("salary"), opItem("income"), opItem("transfer"), opItem("exchange")}},
	{"menu.group.debts", []menuItem{
		opItem("debt_give"), opItem("debt_collect"), opItem("debt_take"), opItem("debt_repay"), opItem("debt_write_off"),
	}},
	{"menu.group.deposits", []menuItem{opItem("deposit_put"), opItem("deposit_withdraw"), opItem("deposit_interest")}},
	{"menu.group.loans", []menuItem{opItem("loan_receive"), opItem("loan_payment"), opItem("loan_accrue_interest")}},
	{"menu.group.stock", []menuItem{
		opItem("purchase"), opItem("consume"), opItem("stock_transfer"), opItem("sale"), opItem("inventory_adjust"),
	}},
	{"menu.group.revalue", []menuItem{opItem("revalue"), opItem("revalue_all")}},
}

// reportItems — меню «Отчёты»; id — как в frontend/src/reports.ts.
var reportItems = []menuItem{
	{"balances", "report.balances"}, {"trial_balance", "report.trialBalance"}, {"account_ledger", "report.accountLedger"},
	{"stock", "report.stock"}, {"consumption", "report.consumption"}, {"income_expense", "report.incomeExpense"},
	{"by_counterparty", "report.byCounterparty"}, {"net_worth", "report.netWorth"},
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

	file := root.AddSubmenu(a.t("menu.file"))
	file.AddText(a.t("menu.create"), keys.CmdOrCtrl("n"), func(*menu.CallbackData) { a.CreateDB() })
	file.AddText(a.t("menu.open"), keys.CmdOrCtrl("o"), func(*menu.CallbackData) { a.OpenDB() })
	file.AddText(a.t("menu.close"), keys.CmdOrCtrl("w"), func(*menu.CallbackData) { a.CloseDB() })
	file.AddSeparator()
	ex := file.AddSubmenu(a.t("menu.exchange"))
	ex.AddText(a.t("menu.export"), nil, func(*menu.CallbackData) { a.emitIfOpen(EventExport) })
	ex.AddSeparator()
	ex.AddText(a.t("menu.exportChart"), nil, func(*menu.CallbackData) { a.emitIfOpen(EventChartExport) })
	ex.AddText(a.t("menu.importChart"), nil, func(*menu.CallbackData) { a.emitIfOpen(EventChartImport) })
	file.AddSeparator()
	a.addSettingsMenu(file.AddSubmenu(a.t("menu.preferences")))
	file.AddSeparator()
	file.AddText(a.t("menu.createTest"), nil, func(*menu.CallbackData) { a.CreateTestDB() })

	if !isMac {
		file.AddSeparator()
		file.AddText(a.t("menu.quit"), keys.CmdOrCtrl("q"), func(*menu.CallbackData) { runtime.Quit(a.ctx) })
	}

	if isMac {
		root.Append(menu.EditMenu())
	}

	ops := root.AddSubmenu(a.t("menu.ops"))
	ops.AddText(a.t("menu.manual"), nil, func(*menu.CallbackData) { a.emitIfOpen(eventOpPrefix + "manual") })

	for _, g := range opGroups {
		ops.AddSeparator()

		sub := ops.AddSubmenu(a.t(g.titleKey))
		for _, it := range g.items {
			sub.AddText(a.t(it.key)+"…", nil, func(*menu.CallbackData) { a.emitIfOpen(eventOpPrefix + it.id) })
		}
	}

	dicts := root.AddSubmenu(a.t("menu.dicts"))
	a.addEventItem(dicts, "tabs.commodities", EventCommodities)
	a.addEventItem(dicts, "tabs.warehouses", EventWarehouses)
	a.addEventItem(dicts, "tabs.counterparties", EventCounterparties)
	a.addEventItem(dicts, "tabs.counterpartyKinds", EventCounterpartyKinds)
	dicts.AddSeparator()
	a.addEventItem(dicts, "tabs.kinds", EventKinds)

	acct := root.AddSubmenu(a.t("menu.accounting"))
	a.addEventItem(acct, "tabs.prices", EventPrices)
	a.addEventItem(acct, "tabs.periods", EventPeriods)

	reports := root.AddSubmenu(a.t("menu.reports"))
	for _, it := range reportItems {
		reports.AddText(a.t(it.key), nil, func(*menu.CallbackData) { a.emitIfOpen(eventReportPrefix + it.id) })
	}

	help := root.AddSubmenu(a.t("menu.help"))
	help.AddText(a.t("menu.history"), nil, func(*menu.CallbackData) { runtime.EventsEmit(a.ctx, EventHistory) })
	help.AddText(a.t("menu.about"), nil, func(*menu.CallbackData) { runtime.EventsEmit(a.ctx, EventAbout) })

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

// addEventItem добавляет в подменю sub пункт с подписью — переводом textKey, который просит фронтенд открыть вкладку
// (событие event) — только при открытой БД.
func (a *App) addEventItem(sub *menu.Menu, textKey, event string) {
	sub.AddText(tabIcons[strings.TrimSuffix(event, ":open")]+" "+a.t(textKey), nil, func(*menu.CallbackData) { a.emitIfOpen(event) })
}

// addSettingsMenu наполняет подменю «Настройки»: настройки БД, язык интерфейса, режим журнала WAL.
func (a *App) addSettingsMenu(sub *menu.Menu) {
	sub.AddText(a.t("menu.settings"), keys.CmdOrCtrl(","), func(*menu.CallbackData) { a.emitIfOpen(EventSettings) })
	sub.AddSeparator()
	a.addLanguageMenu(sub.AddSubmenu(a.t("menu.language")))
	sub.AddCheckbox(a.t("menu.wal"), a.WAL(), nil, func(cd *menu.CallbackData) { a.SetWAL(cd.MenuItem.Checked) })
}

// addLanguageMenu добавляет по пункту на каждый язык. Подписи — коды языков, они не переводятся.
func (a *App) addLanguageMenu(sub *menu.Menu) {
	current := a.lang()

	for _, lang := range i18n.Languages() {
		sub.AddRadio(lang, lang == current, nil, func(*menu.CallbackData) { a.SetLanguage(lang) })
	}
}
