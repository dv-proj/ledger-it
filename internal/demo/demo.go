// Package demo — построитель тестовой БД по сценарию internal/demo через JSON-RPC клиенты.
package demo

import (
	"context"
	"fmt"
	"time"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
)

// Clients — сгенерированные JSON-RPC клиенты сервисов, нужные сценарию.
type Clients struct {
	System      *ledgerv1.SystemServiceClient
	Dictionary  *ledgerv1.DictionaryServiceClient
	Account     *ledgerv1.AccountServiceClient
	Transaction *ledgerv1.TransactionServiceClient
	Operation   *ledgerv1.OperationServiceClient
	Price       *ledgerv1.PriceServiceClient
	Period      *ledgerv1.PeriodServiceClient
	Report      *ledgerv1.ReportServiceClient
	Settings    *ledgerv1.SettingsServiceClient
}

// NewClients создаёт клиенты поверх одного JSON-RPC транспорта.
func NewClients(c *jsonrpc.Client) Clients {
	return Clients{
		System:      ledgerv1.NewSystemServiceClient(c),
		Dictionary:  ledgerv1.NewDictionaryServiceClient(c),
		Account:     ledgerv1.NewAccountServiceClient(c),
		Transaction: ledgerv1.NewTransactionServiceClient(c),
		Operation:   ledgerv1.NewOperationServiceClient(c),
		Price:       ledgerv1.NewPriceServiceClient(c),
		Period:      ledgerv1.NewPeriodServiceClient(c),
		Report:      ledgerv1.NewReportServiceClient(c),
		Settings:    ledgerv1.NewSettingsServiceClient(c),
	}
}

// IDs — идентификаторы созданных объектов.
type IDs struct {
	USD, Coffee, Milk                 int64
	Home                              int64
	Employer, Sber, Pyaterochka, Ivan int64
	Card, CashUSD, Car                int64
	CashRub, Deposit, Loan2, Dacha    int64
	DepositUSD, SubsUSD, InterestUSD  int64
	Food                              int64
	Period                            int64
	Txns                              []int64 // операции 1–8 в порядке сценария
	ClosingTxn                        int64
}

// dates — даты сценария: операции лежат в одном календарном месяце (YYYYMMDD).
type dates struct {
	d1, d2, d5, d20, d25, d26, last int32
	month                           string // YYYY-MM для текстов
}

// previousMonth возвращает даты сценария в месяце, предшествующем месяцу now.
func previousMonth(now time.Time) dates {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	ym := int32(first.Year()*10000) + int32(first.Month())*100 //nolint:gosec // YYYYMM00 помещается в int32
	lastDay := int32(first.AddDate(0, 1, -1).Day())            //nolint:gosec // день месяца
	return dates{d1: ym + 1, d2: ym + 2, d5: ym + 5, d20: ym + 20, d25: ym + 25, d26: ym + 26,
		last: ym + lastDay, month: first.Format("2006-01")}
}

// Build выполняет сценарий internal/demo на пустой БД: Init → справочники → счета → операции 1–9. Все данные и описания
// создаются на языке language (RU_ru/EN_us, пусто = RU_ru); операции укладываются в месяц, предшествующий месяцу now.
func Build(ctx context.Context, c Clients, language string, now time.Time) (IDs, error) {
	b := builder{ctx: ctx, c: c, lang: language, t: textsFor(language), d: previousMonth(now)}
	b.run()
	if b.err != nil {
		return IDs{}, b.err
	}
	return b.ids, nil
}

// builder накапливает первую ошибку, чтобы сценарий читался линейно.
type builder struct {
	ctx  context.Context
	c    Clients
	lang string
	t    texts
	d    dates
	ids  IDs
	err  error
}

func (b *builder) fail(step string, err error) {
	if b.err == nil && err != nil {
		b.err = fmt.Errorf("demo: %s: %w", step, err)
	}
}

func (b *builder) accountID(full string) int64 {
	if b.err != nil {
		return 0
	}
	a, err := b.c.Account.GetByFullCode(b.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: full})
	b.fail("account "+full, err)
	if err != nil {
		return 0
	}
	return a.Id
}

func (b *builder) commodity(code string, n named, kind, unit string, scale int32, expense int64) int64 {
	if b.err != nil {
		return 0
	}
	m, err := b.c.Dictionary.CreateCommodity(b.ctx, &ledgerv1.CreateCommodityRequest{Code: code, Name: n.Name, Kind: kind, Unit: unit,
		Scale: scale, DefaultExpenseAccountId: expense, Note: n.Note})
	b.fail("commodity "+code, err)
	if err != nil {
		return 0
	}
	return m.Id
}

// kindID — идентификатор вида контрагента по умолчанию (по ключу названия) на языке данных.
func (b *builder) kindID(key string) int64 {
	if b.err != nil {
		return 0
	}
	want := datatext.For(b.lang).Names["counterparty_kinds/"+key]
	list, err := b.c.Dictionary.ListCounterpartyKinds(b.ctx, &ledgerv1.Empty{})
	b.fail("counterparty kinds", err)
	if err != nil {
		return 0
	}
	for _, k := range list.Items {
		if k.Name == want {
			return k.Id
		}
	}
	b.fail("counterparty kinds", fmt.Errorf("kind %q not found", want))
	return 0
}

func (b *builder) counterparty(code string, n named, kindID int64) int64 {
	if b.err != nil {
		return 0
	}
	cp, err := b.c.Dictionary.CreateCounterparty(b.ctx, &ledgerv1.CreateCounterpartyRequest{Code: code, Name: n.Name, KindId: kindID,
		Note: n.Note})
	b.fail("counterparty "+code, err)
	if err != nil {
		return 0
	}
	return cp.Id
}

func (b *builder) account(parent, code string, n named, typ, role string, commodity, counterparty int64) int64 {
	pid := b.accountID(parent)
	if b.err != nil {
		return 0
	}
	a, err := b.c.Account.Create(b.ctx, &ledgerv1.CreateAccountRequest{ParentId: pid, Code: code, Name: n.Name, Type: typ, Role: role,
		CommodityId: commodity, CounterpartyId: counterparty, Note: n.Note})
	b.fail("account "+code, err)
	if err != nil {
		return 0
	}
	return a.Id
}

// txn запоминает id операции сценария.
func (b *builder) txn(step string, r *ledgerv1.TransactionResponse, err error) {
	b.fail(step, err)
	if err == nil {
		b.ids.Txns = append(b.ids.Txns, r.Transaction.Id)
	}
}

func (b *builder) run() {
	c, ctx := b.c, b.ctx
	_, err := c.System.Init(ctx, &ledgerv1.InitRequest{BaseCode: baseCode, BaseName: b.t.BaseName, BaseUnit: b.t.BaseUnit, BaseScale: 2,
		CreateDefaultChart: true, Language: b.lang})
	b.fail("init", err)
	if b.err != nil {
		return
	}
	i := &b.ids
	i.Food = b.accountID(datatext.For(b.lang).ChartPath("EXPENSE|CONSUMPTION|FOOD"))
	i.USD = b.commodity("USD", b.t.USD, "currency", "$", 2, 0)
	i.Coffee = b.commodity("COFFEE", b.t.Coffee, "goods", b.t.GramUnit, 0, i.Food)
	i.Milk = b.commodity("MILK", b.t.Milk, "goods", b.t.PieceUnit, 0, i.Food)
	if b.err != nil {
		return
	}
	wh, err := c.Dictionary.CreateWarehouse(ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: b.t.Home.Name, Note: b.t.Home.Note})
	b.fail("warehouse", err)
	if b.err != nil {
		return
	}
	i.Home = wh.Id
	i.Employer = b.counterparty("EMPLOYER", b.t.Employer, b.kindID("employer"))
	i.Sber = b.counterparty("SBER", b.t.Sber, b.kindID("bank"))
	i.Pyaterochka = b.counterparty("PYATEROCHKA", b.t.Shop, b.kindID("shop"))
	i.Ivan = b.counterparty("IVAN", b.t.Ivan, b.kindID("person"))
	i.Card = b.account(datatext.For(b.lang).ChartPath("ASSET|MONEY"), "CARD", b.t.Card, "asset", "bank", 1, 0)
	i.CashUSD = b.account(datatext.For(b.lang).ChartPath("ASSET|MONEY"), "CASH_USD", b.t.CashUSD, "asset", "cash", i.USD, 0)
	i.Car = b.account(datatext.For(b.lang).ChartPath("LIAB|LOANS"), "CAR", b.t.Car, "liability", "loan", 1, i.Sber)
	if b.err != nil {
		return
	}
	b.extraAccounts()
	b.operations()
}

func (b *builder) operations() {
	c, ctx, i := b.c, b.ctx, &b.ids
	t := b.t
	base := func(d int32, cp int64, o op) *ledgerv1.OpBase {
		return &ledgerv1.OpBase{Date: d, CounterpartyId: cp, Description: o.Desc, LineMemos: o.Memos}
	}

	r, err := c.Operation.OpeningBalance(ctx, &ledgerv1.OpeningBalanceRequest{Op: base(b.d.d1, 0, t.Opening1), AccountId: i.Card,
		Qty: 5_000_000})
	b.txn("1 opening card", r, err)
	r, err = c.Operation.OpeningBalance(ctx, &ledgerv1.OpeningBalanceRequest{Op: base(b.d.d1, 0, t.Opening2), AccountId: i.Car,
		Qty: -50_000_000})
	b.txn("1 opening car", r, err)
	r, err = c.Operation.Salary(ctx, &ledgerv1.SalaryRequest{Op: base(b.d.d1, i.Employer, t.Salary), ToAccountId: i.Card, Amount: 15_000_000})
	b.txn("2 salary", r, err)
	r, err = c.Operation.Exchange(ctx, &ledgerv1.ExchangeRequest{Op: base(b.d.d2, 0, t.Exchange), FromAccountId: i.Card, FromAmount: 950_000,
		ToAccountId: i.CashUSD, ToAmount: 10_000})
	b.txn("3 exchange", r, err)
	r, err = c.Operation.Purchase(ctx, &ledgerv1.PurchaseRequest{Op: base(b.d.d5, i.Pyaterochka, t.Purchase), PayAccountId: i.Card,
		PayAmount: 150_000,
		Lines: []*ledgerv1.PurchaseLine{
			{CommodityId: i.Coffee, Qty: 1000, WarehouseId: i.Home, Amount: 120_000, Memo: t.PurchaseCoffee},
			{CommodityId: i.Milk, Qty: 2, WarehouseId: i.Home, Amount: 30_000, ConsumeImmediately: true, Memo: t.PurchaseMilk},
		}})
	b.txn("4 purchase", r, err)
	r, err = c.Operation.Consume(ctx, &ledgerv1.ConsumeRequest{Op: base(b.d.d20, 0, t.Consume),
		Lines: []*ledgerv1.ConsumeLine{{WarehouseId: i.Home, CommodityId: i.Coffee, Qty: 250, Memo: t.ConsumeCoffee}}})
	b.txn("5 consume", r, err)
	r, err = c.Operation.LoanPayment(ctx, &ledgerv1.LoanPaymentRequest{Op: base(b.d.d25, i.Sber, t.Loan), LoanAccountId: i.Car,
		FromAccountId: i.Card,
		Principal:     2_000_000, Interest: 1_500_000})
	b.txn("6 loan payment", r, err)
	r, err = c.Operation.DebtGive(ctx, &ledgerv1.DebtRequest{Op: base(b.d.d26, i.Ivan, t.Debt), MoneyAccountId: i.Card, Amount: 500_000})
	b.txn("7 debt give", r, err)
	if b.err != nil {
		return
	}
	b.extraOperations()
	if b.err != nil {
		return
	}
	_, err = c.Price.Set(ctx, &ledgerv1.SetPriceRequest{CommodityId: i.USD, Date: b.d.last, Qty: 100, Value: 9_600,
		Source: fmt.Sprintf(t.PriceSource, b.d.month)})
	b.fail("8 price", err)
	if b.err != nil {
		return
	}
	r, err = c.Operation.RevalueAll(ctx, &ledgerv1.RevalueAllRequest{Op: base(b.d.last, 0, t.Revalue)})
	b.txn("8 revalue", r, err)
	if b.err != nil {
		return
	}
	p, err := c.Period.Create(ctx, &ledgerv1.CreatePeriodRequest{DateFrom: b.d.d1, DateTo: b.d.last, Note: fmt.Sprintf(t.PeriodNote,
		b.d.month)})
	b.fail("9 period", err)
	if b.err != nil {
		return
	}
	i.Period = p.Id
	cl, err := c.Period.Close(ctx, &ledgerv1.ClosePeriodRequest{Id: p.Id})
	b.fail("9 close", err)
	if err == nil {
		i.ClosingTxn = cl.ClosingTxnId
	}
}
