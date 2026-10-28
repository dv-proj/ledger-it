package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
)

const maxBody = 16 << 20

var (
	unmarshalOpts = protojson.UnmarshalOptions{DiscardUnknown: false}
	marshalOpts   = protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}
)

// Handler — http.Handler JSON-RPC 2.0 (одиночные запросы, batch, уведомления).
type Handler struct {
	reg *Registry
	log *slog.Logger
}

// NewHandler создаёт обработчик; log == nil → slog.Default().
func NewHandler(reg *Registry, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{reg: reg, log: log}
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  json.RawMessage `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"` // nil → null
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		writeJSON(w, response{JSONRPC: version, Error: NewError(CodeParseError, "Parse error: "+err.Error())})
		return
	}
	body = bytes.TrimSpace(body)
	if !json.Valid(body) {
		writeJSON(w, response{JSONRPC: version, Error: NewError(CodeParseError, "Parse error")})
		return
	}
	if len(body) > 0 && body[0] == '[' {
		var items []json.RawMessage
		_ = json.Unmarshal(body, &items)
		if len(items) == 0 {
			writeJSON(w, response{JSONRPC: version, Error: NewError(CodeInvalidRequest, "Invalid Request: empty batch")})
			return
		}
		out := make([]response, 0, len(items))
		for _, it := range items {
			if resp, ok := h.one(r.Context(), it); ok {
				out = append(out, resp)
			}
		}
		if len(out) == 0 { // все уведомления
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, out)
		return
	}
	resp, ok := h.one(r.Context(), body)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// one обрабатывает один запрос; ok=false для уведомления (ответ не нужен).
func (h *Handler) one(ctx context.Context, raw json.RawMessage) (response, bool) {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return response{JSONRPC: version, Error: NewError(CodeInvalidRequest, "Invalid Request")}, true
	}
	resp := response{JSONRPC: version, ID: req.ID}
	notify := req.ID == nil
	if !notify && !validID(req.ID) {
		resp.ID = nil
		resp.Error = NewError(CodeInvalidRequest, "Invalid Request: bad id")
		return resp, true
	}
	var name string
	if req.JSONRPC != version || json.Unmarshal(req.Method, &name) != nil || name == "" {
		resp.Error = NewError(CodeInvalidRequest, `Invalid Request: need "jsonrpc":"2.0" and string "method"`)
		return resp, true // на невалидный запрос отвечаем всегда
	}

	start := time.Now()
	result, err := h.call(ctx, name, req.Params)
	code := 0
	if err != nil {
		resp.Error = err
		code = err.Code
	} else {
		resp.Result = result
	}
	h.log.LogAttrs(ctx, levelFor(code), "rpc", slog.String("method", name),
		slog.Duration("duration", time.Since(start)), slog.Int("code", code), slog.Bool("notification", notify))
	return resp, !notify
}

func levelFor(code int) slog.Level {
	if code == CodeInternalError {
		return slog.LevelError
	}
	return slog.LevelInfo
}

func validID(id json.RawMessage) bool {
	switch id[0] {
	case '"', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'n': // строка, число, null
		return true
	}
	return false
}

// call выполняет метод и превращает любой сбой в *Error.
func (h *Handler) call(ctx context.Context, name string, params json.RawMessage) (res json.RawMessage, rerr *Error) {
	m, ok := h.reg.methods[name]
	if !ok {
		return nil, NewError(CodeMethodNotFound, "Method not found: "+name)
	}
	req := m.newReq()
	switch p := bytes.TrimSpace(params); {
	case len(p) == 0 || string(p) == "null": // пустое сообщение
	case p[0] == '{':
		if err := unmarshalOpts.Unmarshal(p, req); err != nil {
			return nil, NewError(CodeInvalidParams, "Invalid params: "+err.Error())
		}
	default:
		return nil, NewError(CodeInvalidParams, "Invalid params: params must be an object")
	}
	defer func() {
		if p := recover(); p != nil {
			h.log.Error("rpc panic", "method", name, "panic", p)
			res, rerr = nil, NewError(CodeInternalError, "Internal error")
		}
	}()
	out, err := m.call(ctx, req)
	if err != nil {
		var je *Error
		if errors.As(err, &je) {
			return nil, je
		}
		h.log.Error("rpc internal error", "method", name, "err", err)
		return nil, NewError(CodeInternalError, "Internal error")
	}
	b, err := marshalOpts.Marshal(out)
	if err != nil {
		h.log.Error("rpc marshal", "method", name, "err", err)
		return nil, NewError(CodeInternalError, "Internal error")
	}
	var buf bytes.Buffer // protojson нестабилен по пробелам — сжимаем
	if err = json.Compact(&buf, b); err != nil {
		return nil, NewError(CodeInternalError, fmt.Sprintf("Internal error: %v", err))
	}
	return buf.Bytes(), nil
}
