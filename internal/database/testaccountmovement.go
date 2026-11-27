package database

import (
	"context"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// tdMovementLine - строка тестового движения по счету: корр. счет (путь слагов), сумма в целых единицах валюты
// (приход положителен, расход отрицателен) и ключ примечания (пусто - без примечания).
type tdMovementLine struct {
	account []string
	units   int64
	noteKey string
}

// tdMovement - тестовое движение по счету: момент, ключ примечания, счет шапки, строки и признак разноски.
type tdMovement struct {
	month, day, hour, minute int
	noteKey                  string
	account                  []string
	lines                    []tdMovementLine
	posted                   bool
}

// testAccountMovements возвращает тестовые движения по счету: погашение кредитной карты с расчетного счета
// (перевод между денежными счетами вводится в документе счета-отправителя), два разнесенных движения по кредитной
// карте (покупки, исходящий перевод на сберегательный счет и оплата аренды - контрагент по умолчанию счета) и
// черновик по карте. Дни 27-28 прошлого месяца, моменты различны.
func testAccountMovements() []tdMovement {
	return []tdMovement{
		{3, 27, 9, 30, "testdata.account_movement_checking", tdChecking, []tdMovementLine{
			{tdCreditCard, -300, "testdata.loan_card_payment"}, {tdCreditCard, -150, "testdata.loan_card_payment"}}, true},
		{3, 27, 10, 15, "testdata.account_movement_day1", tdCreditCard, []tdMovementLine{{tdFood, -45, noteGroceriesCard},
			{tdSavings, -100, "testdata.account_movement_to_savings"}}, true},
		{3, 27, 19, 40, "testdata.account_movement_day2", tdCreditCard, []tdMovementLine{{tdTransport, -30, "testdata.transport_card"},
			{tdRent, -200, "testdata.account_movement_rent"}}, true},
		{3, 28, 9, 5, "testdata.account_movement_draft", tdCreditCard, []tdMovementLine{{tdFood, -60, noteGroceriesCard},
			{tdSavings, -40, "testdata.account_movement_to_savings"}}, false},
	}
}

// seedTestAccountMovements создает тестовые движения по счету через сервис (CreateAccountMovement) и разносит
// разнесенные (PostAccountMovement). Любое нарушение или ошибка прерывает создание.
func seedTestAccountMovements(ctx context.Context, svc *Service, accounts map[string]tdAccount, first time.Time,
	params CreateParams) error {
	for _, m := range testAccountMovements() {
		header, err := testAccountID(accounts, params, m.account)
		if err != nil {
			return err
		}
		in := ledger.AccountMovementInput{DateTime: FormatDateTime(tdMoment(first, m.month, m.day, m.hour, m.minute)),
			Note: i18n.T(params.Language, m.noteKey), AccountID: header}
		for _, l := range m.lines {
			acc, aerr := testAccountID(accounts, params, l.account)
			if aerr != nil {
				return aerr
			}
			var note string
			if l.noteKey != "" {
				note = i18n.T(params.Language, l.noteKey)
			}
			in.Lines = append(in.Lines, ledger.AccountMovementLineInput{AccountID: acc,
				Amount: ledger.Amount(l.units * int64(params.Currency.Denom)), Note: note})
		}
		saved, vs, err := svc.CreateAccountMovement(ctx, in)
		if err != nil || len(vs) > 0 {
			return seedFailure("seed test account movement", vs, err)
		}
		if !m.posted {
			continue
		}
		if _, vs, err = svc.PostAccountMovement(ctx, saved.ID); err != nil || len(vs) > 0 {
			return seedFailure("post test account movement", vs, err)
		}
	}
	return nil
}
