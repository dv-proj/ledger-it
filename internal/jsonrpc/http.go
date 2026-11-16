package jsonrpc

import (
	"errors"
	"io"
	"net/http"
)

// MaxBodySize - максимальный размер тела запроса.
const MaxBodySize = 1 << 20

// Middleware возвращает middleware (для assetserver.Options.Middleware): POST на path обрабатывается
// сервером, всё остальное передаётся дальше.
func (s *Server) Middleware(path string) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != path || r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodySize))
			if err != nil {
				status := http.StatusBadRequest
				var tooBig *http.MaxBytesError
				if errors.As(err, &tooBig) {
					status = http.StatusRequestEntityTooLarge
				}
				http.Error(w, "cannot read request body", status)
				return
			}
			out := s.Handle(r.Context(), body)
			if out == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(out)
		})
	}
}
