// Package jsonrpc - серверная часть JSON-RPC 2.0: регистрация методов, разбор и диспетчеризация запросов.
// Пакет не зависит от Wails; HTTP-обвязка - в http.go.
package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Коды ошибок JSON-RPC 2.0 и код прикладной ошибки.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
	// CodeApplication - ошибка, возвращённая обработчиком сервиса.
	CodeApplication = -32000
)

const (
	version     = "2.0"
	msgInternal = "Internal error"
)

// Error - ошибка JSON-RPC; обработчик может вернуть её, чтобы управлять кодом и данными ответа.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Error реализует интерфейс error.
func (e *Error) Error() string { return e.Message }

// Handler - обработчик метода: params - сырые параметры запроса (может быть пустым).
// Результат-proto.Message сериализуется protojson, остальное - encoding/json.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

// Registrar - то, что нужно сгенерированному коду для регистрации методов.
type Registrar interface {
	Register(method string, h Handler)
}

// Server диспетчеризует запросы JSON-RPC 2.0 по зарегистрированным методам.
type Server struct {
	log      *slog.Logger
	mu       sync.RWMutex
	handlers map[string]Handler
}

// NewServer создаёт сервер; log используется для сообщений о паниках обработчиков.
func NewServer(log *slog.Logger) *Server {
	return &Server{log: log, handlers: map[string]Handler{}}
}

// Register регистрирует обработчик метода; повторная регистрация заменяет прежний.
func (s *Server) Register(method string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[method] = h
}

// UnmarshalParams разбирает параметры в proto-сообщение. Пустые параметры и null - пустое сообщение;
// не объект или неизвестная структура - ошибка -32602. Неизвестные поля игнорируются.
func UnmarshalParams(params json.RawMessage, msg proto.Message) error {
	p := bytes.TrimSpace(params)
	if len(p) == 0 || bytes.Equal(p, []byte("null")) {
		return nil
	}
	if p[0] != '{' {
		return &Error{Code: CodeInvalidParams, Message: "Invalid params: expected a JSON object"}
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(p, msg); err != nil {
		return &Error{Code: CodeInvalidParams, Message: "Invalid params: " + err.Error()}
	}
	return nil
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	ID      json.RawMessage `json:"id"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
	ID      json.RawMessage `json:"id"`
}

// Handle обрабатывает один запрос и возвращает сырой ответ; для уведомлений (запрос без id) возвращает nil.
func (s *Server) Handle(ctx context.Context, raw []byte) []byte {
	if !json.Valid(raw) {
		return encode(nil, nil, &Error{Code: CodeParseError, Message: "Parse error"})
	}
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		return encode(nil, nil, &Error{Code: CodeInvalidRequest, Message: "Invalid Request: batch is not supported"})
	}
	var req request
	if err := json.Unmarshal(raw, &req); err != nil || req.JSONRPC != version || req.Method == "" {
		return encode(nil, nil, &Error{Code: CodeInvalidRequest, Message: "Invalid Request"})
	}
	notification := len(req.ID) == 0
	result, rpcErr := s.call(ctx, &req)
	if notification {
		return nil
	}
	return encode(req.ID, result, rpcErr)
}

func (s *Server) call(ctx context.Context, req *request) (res json.RawMessage, rpcErr *Error) {
	s.mu.RLock()
	h, ok := s.handlers[req.Method]
	s.mu.RUnlock()
	if !ok {
		return nil, &Error{Code: CodeMethodNotFound, Message: "Method not found: " + req.Method}
	}
	defer func() {
		if r := recover(); r != nil {
			s.log.ErrorContext(ctx, "jsonrpc handler panic", "method", req.Method, "panic", fmt.Sprint(r))
			res, rpcErr = nil, &Error{Code: CodeInternalError, Message: msgInternal}
		}
	}()
	out, err := h(ctx, req.Params)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return nil, e
		}
		return nil, &Error{Code: CodeApplication, Message: err.Error()}
	}
	b, err := marshalResult(out)
	if err != nil {
		s.log.ErrorContext(ctx, "jsonrpc result marshal failed", "method", req.Method, "err", err)
		return nil, &Error{Code: CodeInternalError, Message: msgInternal}
	}
	return b, nil
}

func marshalResult(v any) (json.RawMessage, error) {
	if m, ok := v.(proto.Message); ok {
		return protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(m)
	}
	return json.Marshal(v)
}

// encode собирает ответ; id == nil превращается в null.
func encode(id, result json.RawMessage, e *Error) []byte {
	resp := response{JSONRPC: version, ID: id}
	if len(resp.ID) == 0 {
		resp.ID = json.RawMessage("null")
	}
	if e != nil {
		resp.Error = e
	} else {
		resp.Result = result
		if len(resp.Result) == 0 {
			resp.Result = json.RawMessage("null")
		}
	}
	b, err := json.Marshal(resp)
	if err != nil {
		// Data ошибки не сериализуется - отдаём ошибку без неё
		resp.Error = &Error{Code: CodeInternalError, Message: msgInternal}
		resp.Result = nil
		b, _ = json.Marshal(resp)
	}
	return b
}
