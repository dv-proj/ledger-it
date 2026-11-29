package database

import (
	"context"
	"database/sql"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// exchangePlan - то, из чего строится операция главной книги разнесенного обмена.
type exchangePlan struct {
	input ledger.ExchangeFullInput
	vs    []ledger.Violation
}

// planExchange находит торговые счета валют обмена; набор аналитик обмена ставится во все проводки. Нет торгового
// счета валюты - нарушение.
func planExchange(ctx context.Context, tx *sql.Tx, x ledger.Exchange) (exchangePlan, error) {
	p := exchangePlan{input: ledger.ExchangeFullInput{FromAccount: x.FromAccount.ID, ToAccount: x.ToAccount.ID,
		FromAmount: x.FromAmount, ToAmount: x.ToAmount, AnalyticSet: x.AnalyticSet.ID}}
	var err error
	if p.input.FromTrading, err = tradingAccountOf(ctx, tx, x.FromAccount.Currency.ID); err != nil {
		return exchangePlan{}, err
	}
	if p.input.FromTrading == 0 {
		p.vs = append(p.vs, ledger.ExchangeTradingAccountMissing(ledger.FieldExchangeFromAccount, x.FromAccount.Currency.ID))
	}
	if p.input.ToTrading, err = tradingAccountOf(ctx, tx, x.ToAccount.Currency.ID); err != nil {
		return exchangePlan{}, err
	}
	if p.input.ToTrading == 0 {
		p.vs = append(p.vs, ledger.ExchangeTradingAccountMissing(ledger.FieldExchangeToAccount, x.ToAccount.Currency.ID))
	}
	return p, nil
}

// PostExchange разносит обмен в одной транзакции: создает операцию главной книги (дата и примечание обмена, тип
// currency_exchange) с четырьмя проводками - кредит счета "отдаю" на from_amount, дебет торгового счета его валюты,
// дебет счета "получаю" на to_amount, кредит торгового счета ее валюты (ledger.ExchangeLines), проводит ее штатным
// путем (postBatchTx: проверки типа, курс, остатки счетов) и проставляет exchange_table.ledger_batch_id.
// Наборы аналитик: у проводки "получаю" - набор аналитик обмена, иначе набор аналитик по умолчанию счета; у проводки
// "отдаю" - набор аналитик по умолчанию счета; торговые проводки без набора аналитик.
// При любом нарушении (нет торгового счета валюты, счет требует набора аналитик, а его нет, и т. п.) возвращает все
// найденные и ничего не создает; у нарушений проводок в Params["exchange_field"] указано поле обмена, которое
// нужно исправить. Обмен уже разнесен - нарушение; неизвестный id - ErrExchangeNotFound.
func (s *Service) PostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error) {
	return inTx(ctx, s, "exchange post", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := readExchange(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if cur.Posted {
			return []ledger.Violation{ledger.ExchangeAlreadyPosted(id)}, nil
		}
		plan, err := planExchange(ctx, tx, cur)
		if err != nil || len(plan.vs) > 0 {
			return plan.vs, err
		}
		vs, err := postDocBatch(ctx, tx, exchangeLink(id), ledger.BatchInput{DateTime: cur.DateTime,
			Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note), OperationID: ledger.CurrencyExchange,
			Lines: ledger.ExchangeLines(plan.input)})
		return withDocField(vs, ledger.ParamExchangeField, ledger.ExchangeFieldOf), err
	}, func(tx *sql.Tx) (ledger.Exchange, error) { return readExchange(ctx, tx, id) }))
}

// exchangeLink - связь обмена id с его операцией главной книги.
func exchangeLink(id ledger.ExchangeID) docBatchLink {
	return docBatchLink{table: "exchange_table", what: "exchange", id: int64(id)}
}

// UnpostExchange отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostDocBatch: остатки счетов возвращаются; курс в exchange_rates, как при UnpostBatch, остается), сбрасывает
// exchange_table.ledger_batch_id и удаляет операцию вместе с проводками. Нарушения отката проведения
// возвращаются, ничего не меняя. Обмен не разнесен - нарушение; неизвестный id - ErrExchangeNotFound.
func (s *Service) UnpostExchange(ctx context.Context, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error) {
	return inTx(ctx, s, "exchange unpost", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		cur, err := readExchange(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if !cur.Posted {
			return []ledger.Violation{ledger.ExchangeNotPosted(id)}, nil
		}
		return unpostDocBatch(ctx, tx, exchangeLink(id), cur.BatchID, nil)
	}, func(tx *sql.Tx) (ledger.Exchange, error) { return readExchange(ctx, tx, id) }))
}
