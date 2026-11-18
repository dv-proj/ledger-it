package database

import (
	"context"
	"fmt"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// tdExchange - тестовый обмен валюты (таблица exchange_table): месяц, день, время (как у tdBatch), ключ
// примечания, контрагент (полный код; пусто - без контрагента), счет "отдаю" и счет "получаю" (пути слагов) с
// суммами в целых единицах валют счетов, признак разноски.
type tdExchange struct {
	month, day, hour, minute int
	noteKey                  string
	counterparty             string
	from                     []string
	fromUnits                int64
	to                       []string
	toUnits                  int64
	posted                   bool
}

// testExchanges возвращает тестовые обмены валюты в хронологическом порядке: покупка и частичная продажа
// первой иностранной валюты (разнесены), обмен второй иностранной валюты на первую с контрагентом (разнесен)
// и неразнесенная покупка второй иностранной валюты (черновик). Все дни не позже 28-го, а моменты различны и
// не совпадают с моментами тестовых операций: курс, выведенный при разноске, не перезаписывает чужие курсы.
// Остатки счетов остаются неотрицательными: средств хватает после операций testBatches.
func testExchanges() []tdExchange {
	return []tdExchange{
		{3, 8, 12, 0, "testdata.exchange_buy_first", "", tdChecking, 560, tdForeignA, 500, true},
		{3, 14, 10, 0, "testdata.exchange_sell_first", "", tdForeignA, 300, tdChecking, 354, true},
		{3, 18, 15, 0, "testdata.exchange_second_to_first", tdFriend, tdForeignB, 200, tdForeignA, 230, true},
		{3, 28, 18, 0, "testdata.exchange_planned_second", "", tdChecking, 300, tdForeignB, 260, false},
	}
}

// seedTestExchanges добавляет тестовые обмены валюты: каждый создается через CreateExchange, разнесенные -
// разносятся через PostExchange (операция главной книги, курс и остатки - как в рабочем коде). Любое
// нарушение или ошибка прерывает создание.
func seedTestExchanges(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	counterparties map[string]ledger.CounterpartyID, first time.Time, params CreateParams) error {
	for _, x := range testExchanges() {
		in, err := x.input(accounts, counterparties, first, params)
		if err != nil {
			return err
		}
		saved, vs, err := svc.CreateExchange(ctx, in)
		if err != nil {
			return fmt.Errorf("seed test exchange %q: %w", x.noteKey, err)
		}
		if len(vs) > 0 {
			return fmt.Errorf("seed test exchange %q: violation %s", x.noteKey, vs[0].Message)
		}
		if !x.posted {
			continue
		}
		if _, vs, err = svc.PostExchange(ctx, saved.ID); err != nil {
			return fmt.Errorf("post test exchange %q: %w", x.noteKey, err)
		}
		if len(vs) > 0 {
			return fmt.Errorf("post test exchange %q: violation %s", x.noteKey, vs[0].Message)
		}
	}
	return nil
}

// input строит значения обмена для сохранения: суммы переводятся в минимальные единицы валют счетов.
func (x tdExchange) input(accounts map[string]tdAccount, counterparties map[string]ledger.CounterpartyID,
	first time.Time, params CreateParams) (ledger.ExchangeInput, error) {
	in := ledger.ExchangeInput{DateTime: FormatDateTime(tdMoment(first, x.month, x.day, x.hour, x.minute)),
		Note: i18n.T(params.Language, x.noteKey)}
	var from, to tdAccount
	for _, side := range []struct {
		path []string
		dst  *tdAccount
	}{{x.from, &from}, {x.to, &to}} {
		code := accountFullCode(params, side.path)
		acc, ok := accounts[code]
		if !ok {
			return in, fmt.Errorf("seed test exchange %q: account %q not found", x.noteKey, code)
		}
		*side.dst = acc
	}
	in.FromAccountID, in.FromAmount = from.id, ledger.Amount(x.fromUnits*int64(from.denom))
	in.ToAccountID, in.ToAmount = to.id, ledger.Amount(x.toUnits*int64(to.denom))
	if x.counterparty != "" {
		cp, ok := counterparties[x.counterparty]
		if !ok {
			return in, fmt.Errorf("seed test exchange %q: counterparty %q not found", x.noteKey, x.counterparty)
		}
		in.CounterpartyID = cp
	}
	return in, nil
}
