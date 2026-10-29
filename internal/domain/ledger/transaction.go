// Package ledger — агрегат Transaction с проводками, оценка (Valuation) и PostingService.
package ledger

import (
	"slices"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Header — шапка операции.
type Header struct {
	Date           shared.Date
	Kind           shared.TransactionKind
	OperationType  shared.OperationType
	CounterpartyID shared.CounterpartyID
	Description    shared.Description
	ReversesID     shared.TransactionID // 0 = не сторно
	PeriodID       shared.PeriodID      // только для closing
	IdempotencyKey shared.IdempotencyKey
	CreatedAt      shared.DateTime
	UpdatedAt      shared.DateTime
	Draft          bool                   // черновик: проведение отменено или не выполнялось, проводок нет
	Params         shared.OperationParams // исходные параметры документа ("" = не сохранены)
}

// Posting — проводка (сущность внутри агрегата) как значение.
type Posting struct {
	ID             shared.PostingID
	LineNo         shared.LineNo
	AccountID      shared.AccountID
	CommodityID    shared.CommodityID
	Qty            shared.Quantity
	Value          shared.Amount
	CounterpartyID shared.CounterpartyID
	Memo           shared.Memo
}

// Transaction — агрегат «операция»: шапка + проводки. Всегда сбалансирован (SUM(value) = 0), не меньше двух
// проводок, в базовой валюте qty = value.
type Transaction struct {
	id       shared.TransactionID
	h        Header
	postings []Posting
}

// NewTransaction строит операцию и проверяет инварианты; line_no назначаются с 1 по порядку.
func NewTransaction(h Header, ps []Posting, base shared.CommodityID) (*Transaction, error) {
	if _, err := shared.ParseDate(int32(h.Date)); err != nil {
		return nil, err
	}
	switch {
	case h.Kind == "":
		return nil, shared.Validation("kind", "kind is required").Reason("REQUIRED")
	case h.OperationType == "":
		return nil, shared.Validation("operation_type", "operation_type is required").Reason("REQUIRED")
	case len(ps) < 2:
		return nil, shared.NewError(shared.NameUnbalanced, "a transaction needs at least two postings").Reason("TOO_FEW_POSTINGS").With("postings", len(ps))
	}
	ps = slices.Clone(ps)
	var sum shared.Amount
	for i := range ps {
		p := &ps[i]
		p.ID, p.LineNo = 0, shared.LineNo(i+1)
		switch {
		case p.AccountID <= 0:
			return nil, shared.Validation("account_id", "account is required").Reason("REQUIRED").With("line_no", i+1)
		case p.CommodityID <= 0:
			return nil, shared.Validation("commodity_id", "commodity is required").Reason("REQUIRED").With("line_no", i+1)
		case p.CommodityID == base && shared.AmountOfBase(p.Qty) != p.Value:
			return nil, shared.Validation("value", "qty must equal value in the base currency").Reason("QTY_NOT_EQUAL_VALUE").With("line_no", i+1)
		case p.Qty == 0 && p.Value == 0:
			return nil, shared.Validation("qty", "empty posting: qty and value are zero").Reason("EMPTY_POSTING").With("line_no", i+1)
		}
		var err error
		if sum, err = sum.Add(p.Value); err != nil {
			return nil, err
		}
	}
	if sum != 0 {
		return nil, shared.NewError(shared.NameUnbalanced, "SUM(value) = %d, want 0", sum).Reason("SUM_NOT_ZERO").With("sum", int64(sum))
	}
	h.UpdatedAt = h.CreatedAt
	return &Transaction{h: h, postings: ps}, nil
}

// NewDraft строит черновик: шапка без проводок.
func NewDraft(h Header) (*Transaction, error) {
	if _, err := shared.ParseDate(int32(h.Date)); err != nil {
		return nil, err
	}
	switch {
	case h.Kind == "":
		return nil, shared.Validation("kind", "kind is required").Reason("REQUIRED")
	case h.OperationType == "":
		return nil, shared.Validation("operation_type", "operation_type is required").Reason("REQUIRED")
	}
	h.Draft, h.UpdatedAt = true, h.CreatedAt
	return &Transaction{h: h}, nil
}

// Restore восстанавливает операцию из хранилища без проверок.
func Restore(id shared.TransactionID, h Header, ps []Posting) *Transaction {
	return &Transaction{id: id, h: h, postings: ps}
}

// ID — идентификатор (0 у несохранённой).
func (t *Transaction) ID() shared.TransactionID { return t.id }

// Header — шапка.
func (t *Transaction) Header() Header { return t.h }

// Postings — копия проводок.
func (t *Transaction) Postings() []Posting { return slices.Clone(t.postings) }

// Date — дата операции.
func (t *Transaction) Date() shared.Date { return t.h.Date }

// Stored присваивает id и id проводок после записи (вызывает репозиторий).
func (t *Transaction) Stored(id shared.TransactionID, postingIDs []shared.PostingID) {
	t.id = id
	for i := range t.postings {
		if i < len(postingIDs) {
			t.postings[i].ID = postingIDs[i]
		}
	}
}

// IsDraft — операция не проведена.
func (t *Transaction) IsDraft() bool { return t.h.Draft }

// CheckDraft — операция должна быть черновиком (иначе CONFLICT).
func (t *Transaction) CheckDraft() error {
	if !t.h.Draft {
		return shared.Conflict("transaction %d is posted: unpost it first", t.id).Reason("TXN_POSTED")
	}
	return nil
}

// Unpost отменяет проведение: проводки снимаются, операция становится черновиком. closing и сторно не
// отменяются (IMMUTABLE), черновик — CONFLICT. Без сохранённых параметров документа берутся fallback.
func (t *Transaction) Unpost(fallback shared.OperationParams, now shared.DateTime) error {
	switch {
	case t.h.Draft:
		return shared.Conflict("transaction %d is already a draft", t.id).Reason("TXN_IS_DRAFT")
	case t.h.Kind == shared.KindClosing:
		return shared.NewError(shared.NameImmutable, "closing transactions are unposted only by Period.Reopen").Reason("CLOSING_TXN")
	case t.h.Kind == shared.KindReversal:
		return shared.NewError(shared.NameImmutable, "a reversal cannot be unposted: delete it").Reason("REVERSAL_TXN")
	}
	if t.h.Params == "" {
		t.h.Params = fallback
	}
	t.h.Draft, t.h.UpdatedAt, t.postings = true, now, nil
	return nil
}

// Replace делает t новой версией черновика d: id, момент создания и ключ идемпотентности (если новый не задан)
// берутся у черновика, момент создания t становится моментом изменения.
func (t *Transaction) Replace(d *Transaction) {
	t.id = d.id
	t.h.UpdatedAt, t.h.CreatedAt = t.h.CreatedAt, d.h.CreatedAt
	if t.h.IdempotencyKey == "" {
		t.h.IdempotencyKey = d.h.IdempotencyKey
	}
}

// SetHeader меняет описание и/или контрагента (nil = не менять).
func (t *Transaction) SetHeader(desc *shared.Description, cp *shared.CounterpartyID, now shared.DateTime) {
	if desc != nil {
		t.h.Description = *desc
	}
	if cp != nil {
		t.h.CounterpartyID = *cp
	}
	t.h.UpdatedAt = now
}

// CheckDeletable — операции closing удаляются только через Period.Reopen.
func (t *Transaction) CheckDeletable() error {
	if t.h.Kind == shared.KindClosing {
		return shared.NewError(shared.NameImmutable, "closing transactions are deleted only by Period.Reopen").Reason("CLOSING_TXN")
	}
	return nil
}

// ReversalParams — параметры сторно.
type ReversalParams struct {
	Date           shared.Date
	Description    shared.Description
	IdempotencyKey shared.IdempotencyKey
	Now            shared.DateTime
}

// Reversal строит сторно: те же счета, обратные знаки qty и value, reverses_txn_id = id.
func (t *Transaction) Reversal(p ReversalParams, base shared.CommodityID) (*Transaction, error) {
	if t.h.Kind == shared.KindClosing {
		return nil, shared.NewError(shared.NameImmutable, "closing transactions cannot be reversed").Reason("CLOSING_TXN")
	}
	if t.h.Draft {
		return nil, shared.Conflict("transaction %d is a draft: there is nothing to reverse", t.id).Reason("TXN_IS_DRAFT")
	}
	ps := t.Postings()
	for i := range ps {
		var err error
		if ps[i].Qty, err = ps[i].Qty.Neg(); err != nil {
			return nil, err
		}
		if ps[i].Value, err = ps[i].Value.Neg(); err != nil {
			return nil, err
		}
	}
	h := Header{Date: p.Date, Kind: shared.KindReversal, OperationType: shared.OperationReversal, CounterpartyID: t.h.CounterpartyID,
		Description: p.Description, ReversesID: t.id, IdempotencyKey: p.IdempotencyKey, CreatedAt: p.Now}
	return NewTransaction(h, ps, base)
}
