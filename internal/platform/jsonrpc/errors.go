package jsonrpc

import "fmt"

// Стандартные коды JSON-RPC 2.0.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// Прикладные коды (api/jsonrpc/README.md).
const (
	CodeNotFound          = -32001
	CodeValidation        = -32002
	CodePeriodClosed      = -32003
	CodeUnbalanced        = -32004
	CodeInsufficientQty   = -32005
	CodeNoPrice           = -32006
	CodeConflict          = -32007
	CodeNotInitialized    = -32008
	CodeOverflow          = -32009
	CodeAccountClosed     = -32010
	CodePeriodClosing     = -32011
	CodeImmutable         = -32012
	CodeCommodityMismatch = -32013
	CodeInvalidCode       = -32014
	CodeInvalidSeparator  = -32015
	CodeTreeConflict      = -32016
	CodeExportWriteFailed = -32017
)

// AppErrorNames — имена прикладных ошибок по кодам (error.data.name).
var AppErrorNames = map[int]string{
	CodeNotFound:          "NOT_FOUND",
	CodeValidation:        "VALIDATION",
	CodePeriodClosed:      "PERIOD_CLOSED",
	CodeUnbalanced:        "UNBALANCED",
	CodeInsufficientQty:   "INSUFFICIENT_QTY",
	CodeNoPrice:           "NO_PRICE",
	CodeConflict:          "CONFLICT",
	CodeNotInitialized:    "NOT_INITIALIZED",
	CodeOverflow:          "OVERFLOW",
	CodeAccountClosed:     "ACCOUNT_CLOSED",
	CodePeriodClosing:     "PERIOD_CLOSING",
	CodeImmutable:         "IMMUTABLE",
	CodeCommodityMismatch: "COMMODITY_MISMATCH",
	CodeInvalidCode:       "INVALID_CODE",
	CodeInvalidSeparator:  "INVALID_SEPARATOR",
	CodeTreeConflict:      "TREE_CONFLICT",
	CodeExportWriteFailed: "EXPORT_WRITE_FAILED",
}

// version — значение поля jsonrpc.
const version = "2.0"

// ErrorData — error.data прикладной ошибки.
type ErrorData struct {
	Name    string         `json:"name"`
	Details map[string]any `json:"details,omitempty"`
}

// Error — ошибка JSON-RPC: одновременно go-error и тело поля error ответа.
type Error struct {
	Code    int        `json:"code"`
	Message string     `json:"message"`
	Data    *ErrorData `json:"data,omitempty"`
}

// NewError создаёт стандартную ошибку без data.
func NewError(code int, msg string) *Error { return &Error{Code: code, Message: msg} }

// NewAppError создаёт прикладную ошибку; имя берётся из AppErrorNames по коду.
func NewAppError(code int, msg string, details map[string]any) *Error {
	return &Error{Code: code, Message: msg, Data: &ErrorData{Name: AppErrorNames[code], Details: details}}
}

func (e *Error) Error() string {
	if e.Data != nil {
		return fmt.Sprintf("jsonrpc %d %s: %s", e.Code, e.Data.Name, e.Message)
	}
	return fmt.Sprintf("jsonrpc %d: %s", e.Code, e.Message)
}

// Name возвращает имя прикладной ошибки ("" для стандартных).
func (e *Error) Name() string {
	if e.Data == nil {
		return ""
	}
	return e.Data.Name
}
