package desktop

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

// rpcPath — HTTP-адрес API: фронтенд вызывает методы как fetch("/rpc", {method: "POST"}) с запросом JSON-RPC 2.0.
const rpcPath = "/rpc"

// maxRPCBody — наибольший размер тела запроса, читаемый для ответа «БД не открыта».
const maxRPCBody = 8 << 20

// Ошибка «БД не открыта»: код сервера (-32000, диапазон прикладных ошибок) и имя в error.data.name.
const (
	codeNoDB = -32000
	nameNoDB = "NO_DB"
)

// rpcHandler возвращает http.Handler для AssetServer.Handler Wails: Wails вызывает его для не-GET запросов
// и GET, которых нет среди ресурсов. /rpc передаётся обработчику открытой БД (internal/server); без открытой БД
// отвечает ошибкой JSON-RPC NO_DB. Остальное — 404.
func (a *App) rpcHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != rpcPath {
			http.NotFound(w, r)

			return
		}

		a.mu.Lock()
		h := a.handler
		a.mu.Unlock()

		if h == nil {
			writeNoDB(w, r)

			return
		}

		h.ServeHTTP(w, r)
	})
}

// writeNoDB отвечает на запрос JSON-RPC ошибкой «БД не открыта»; id берётся из одиночного запроса.
func writeNoDB(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID json.RawMessage `json:"id"`
	}

	body, _ := io.ReadAll(io.LimitReader(r.Body, maxRPCBody))
	_ = json.Unmarshal(bytes.TrimSpace(body), &req)

	if len(req.ID) == 0 {
		req.ID = json.RawMessage("null")
	}

	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      req.ID,
		"error": map[string]any{
			"code":    codeNoDB,
			"message": "database is not open",
			"data":    map[string]any{"name": nameNoDB},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
