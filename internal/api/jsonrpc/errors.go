package jsonrpc

import (
	"errors"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
)

// codeByName — код JSON-RPC по имени доменной ошибки (api/jsonrpc/README.md).
var codeByName = func() map[shared.ErrorName]int {
	m := make(map[shared.ErrorName]int, len(jsonrpc.AppErrorNames))
	for code, name := range jsonrpc.AppErrorNames {
		m[shared.ErrorName(name)] = code
	}
	return m
}()

// mapErr переводит доменные ошибки в прикладные ошибки JSON-RPC с error.data = {name, details}.
// Прочие ошибки возвращаются как есть (runtime превратит их в -32603).
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	var je *jsonrpc.Error
	if errors.As(err, &je) {
		return err
	}
	if de, ok := shared.AsError(err); ok {
		if code, found := codeByName[de.Name]; found {
			return jsonrpc.NewAppError(code, de.Message, de.Details)
		}
	}
	return err
}

// call оборачивает результат сценария: ошибка отображается, при успехе вызывается conv.
func call[T, R any](v T, err error, conv func(T) R) (R, error) {
	if err != nil {
		var zero R
		return zero, mapErr(err)
	}
	return conv(v), nil
}
