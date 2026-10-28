// Package operations — построители бизнес-операций (domain/operations/README.md): каждая операция — чистая функция, которая по
// типизированной команде и заранее загруженным данным строит ledger.Draft. Построитель не ходит в БД и не
// считает себестоимость — это делает ledger.PostingService (уменьшения по средней, переносы, рынок, балансировка).
//
// Шаблон для новой операции Xxx:
//
//	// XxxInput — команда: Header + счета/суммы в доменных типах (счета уже найдены или автосозданы сценарием).
//	type XxxInput struct {
//		Header Header
//		To     Account          // снимок нужных атрибутов счёта (id, commodity, тип, роль)
//		Amount shared.Quantity
//		Value  *shared.Amount   // явная оценка (nil = по правилам движка)
//	}
//
//	// Xxx проверяет команду и строит черновик.
//	func Xxx(env Env, in XxxInput) (ledger.Draft, error) {
//		d := in.Header.Draft(shared.KindRegular, shared.OperationXxx)
//		sys, err := env.System(shared.SysSomething) // системный счёт, если он нужен строкой
//		...
//		d.Lines = []ledger.Line{{AccountID: in.To.ID, Qty: in.Amount, Value: in.Value},
//			{AccountID: sys, CarryFromLine: 1}} // строка в базовой валюте с переносом: value = −value строки 1, qty = value
//		d.BalanceTo, d.BalanceToLoss = shared.SysFxGain, shared.SysFxLoss // если разница оценки допустима
//		return d, nil
//	}
//
// Сценарий app/commands.Operations.post: RequireInit → проверка idempotency_key (повтор → replayed) → загрузка
// счетов/остатков/цен → вызов построителя → PostingService.Post(dryRun). Пустой Draft.Lines = «нечего проводить»
// (сценарий возвращает ответ без операции с предупреждением).
package operations
