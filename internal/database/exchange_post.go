package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// withAutoBypass выполняет fn при действующем обходе защиты автоматических операций: строка-признак
// ledger_auto_bypass вставляется перед fn и удаляется после нее (в том числе при ошибке fn). Строка живет
// только внутри транзакции tx: ее не пропустит фиксация (отложенный внешний ключ guard), откат убирает сама
// транзакция. Вызывать только из разноски и отмены разноски автоматических операций (обмен валюты, складской журнал).
func withAutoBypass(ctx context.Context, tx *sql.Tx, fn func() error) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
		return fmt.Errorf("enable automatic batch bypass: %w", err)
	}
	fnErr := fn()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ledger_auto_bypass`); err != nil && fnErr == nil {
		return fmt.Errorf("disable automatic batch bypass: %w", err)
	}
	return fnErr
}

// effectiveDefaultCounterparty возвращает действующего контрагента по умолчанию счета (собственного либо
// ближайшего предка с заданным); 0 - не задан.
func effectiveDefaultCounterparty(ctx context.Context, q queryer, id ledger.AccountID) (ledger.CounterpartyID, error) {
	var cp sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT `+effectiveDefaultCounterpartyID+` FROM ledger_accounts a WHERE a.id = ?`,
		int64(id)).Scan(&cp); err != nil {
		return 0, fmt.Errorf("read default counterparty of account %d: %w", id, err)
	}
	return ledger.CounterpartyID(cp.Int64), nil
}

// exchangePlan - то, из чего строится операция главной книги разнесенного обмена.
type exchangePlan struct {
	input ledger.ExchangeFullInput
	vs    []ledger.Violation
}

// planExchange находит торговые счета валют обмена и контрагентов проводок: по счету "отдаю" - контрагент по
// умолчанию счета, по счету "получаю" - контрагент обмена, а если он не задан, контрагент по умолчанию счета.
// Торговые проводки контрагента не получают. Нет торгового счета валюты - нарушение.
func planExchange(ctx context.Context, tx *sql.Tx, x ledger.Exchange) (exchangePlan, error) {
	p := exchangePlan{input: ledger.ExchangeFullInput{FromAccount: x.FromAccount.ID, ToAccount: x.ToAccount.ID,
		FromAmount: x.FromAmount, ToAmount: x.ToAmount}}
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
	if p.input.FromCounterparty, err = effectiveDefaultCounterparty(ctx, tx, x.FromAccount.ID); err != nil {
		return exchangePlan{}, err
	}
	p.input.ToCounterparty = x.Counterparty.ID
	if p.input.ToCounterparty == 0 {
		if p.input.ToCounterparty, err = effectiveDefaultCounterparty(ctx, tx, x.ToAccount.ID); err != nil {
			return exchangePlan{}, err
		}
	}
	return p, nil
}

// PostExchange разносит обмен в одной транзакции: создает операцию главной книги (дата и примечание обмена, тип
// currency_exchange) с четырьмя проводками - кредит счета "отдаю" на from_amount, дебет торгового счета его валюты,
// дебет счета "получаю" на to_amount, кредит торгового счета ее валюты (ledger.ExchangeLines), проводит ее штатным
// путем (postBatchTx: проверки типа, курс, остатки счетов) и проставляет exchange_table.ledger_batch_id.
// Контрагенты: у проводки "получаю" - контрагент обмена, иначе контрагент по умолчанию счета; у проводки
// "отдаю" - контрагент по умолчанию счета; торговые проводки без контрагента.
// При любом нарушении (нет торгового счета валюты, счет требует контрагента, а его нет, и т. п.) возвращает все
// найденные и ничего не создает; у нарушений проводок в Params["exchange_field"] указано поле обмена, которое
// нужно исправить. Обмен уже разнесен - нарушение; неизвестный id - ErrExchangeNotFound.
func (s *Service) PostExchange(ctx context.Context, id ledger.ExchangeID) (_ ledger.Exchange, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.Exchange{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Exchange{}, nil, fmt.Errorf("begin exchange post: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := readExchange(ctx, tx, id)
	if err != nil {
		return ledger.Exchange{}, nil, err
	}
	if cur.Posted {
		return ledger.Exchange{}, []ledger.Violation{ledger.ExchangeAlreadyPosted(id)}, nil
	}
	plan, err := planExchange(ctx, tx, cur)
	if err != nil || len(plan.vs) > 0 {
		return ledger.Exchange{}, plan.vs, err
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note),
			OperationID: ledger.CurrencyExchange,
			Lines:       ledger.ExchangeLines(plan.input)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE exchange_table SET ledger_batch_id = ? WHERE id = ?`,
			int64(batch), int64(id)); werr != nil {
			return fmt.Errorf("link exchange %d to batch %d: %w", id, batch, werr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.Exchange{}, markExchangeFields(vs), err
	}
	return commitExchange(ctx, tx, id)
}

// markExchangeFields добавляет нарушениям проводок в Params["exchange_field"] поле обмена, которое нужно исправить.
func markExchangeFields(vs []ledger.Violation) []ledger.Violation {
	for i, v := range vs {
		field := ledger.ExchangeFieldOf(v)
		if field == "" {
			continue
		}
		params := make(map[string]string, len(v.Params)+1)
		for k, val := range v.Params {
			params[k] = val
		}
		params[ledger.ParamExchangeField] = field
		vs[i].Params = params
	}
	return vs
}

// commitExchange читает обмен и фиксирует транзакцию.
func commitExchange(ctx context.Context, tx *sql.Tx, id ledger.ExchangeID) (ledger.Exchange, []ledger.Violation, error) {
	ex, err := readExchange(ctx, tx, id)
	if err != nil {
		return ledger.Exchange{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Exchange{}, nil, fmt.Errorf("commit exchange posting: %w", err)
	}
	return ex, nil, nil
}

// UnpostExchange отменяет разноску в одной транзакции: снимает проведение операции главной книги штатным путем
// (unpostBatchTx: остатки счетов возвращаются; курс в exchange_rates, как при UnpostBatch, остается), удаляет
// операцию вместе с проводками и сбрасывает exchange_table.ledger_batch_id. Нарушения отката проведения
// возвращаются, ничего не меняя. Обмен не разнесен - нарушение; неизвестный id - ErrExchangeNotFound.
func (s *Service) UnpostExchange(ctx context.Context, id ledger.ExchangeID) (_ ledger.Exchange, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.Exchange{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Exchange{}, nil, fmt.Errorf("begin exchange unpost: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := readExchange(ctx, tx, id)
	if err != nil {
		return ledger.Exchange{}, nil, err
	}
	if !cur.Posted {
		return ledger.Exchange{}, []ledger.Violation{ledger.ExchangeNotPosted(id)}, nil
	}
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, cur.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `UPDATE exchange_table SET ledger_batch_id = NULL WHERE id = ?`, int64(id)); uerr != nil {
			return fmt.Errorf("unlink exchange %d: %w", id, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(cur.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of exchange %d: %w", cur.BatchID, id, uerr)
		}
		return nil
	})
	if err != nil || len(vs) > 0 {
		return ledger.Exchange{}, vs, err
	}
	return commitExchange(ctx, tx, id)
}
