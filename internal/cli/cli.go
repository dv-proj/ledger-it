// Package cli - режим командной строки: открыть БД, выполнить команды JSON-RPC 2.0 тем же диспетчером,
// что обслуживает фронтенд, и вывести ответы в stdout. Пакет не зависит от Wails.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dv-proj/ledger-it/internal/jsonrpc"
)

// Коды возврата процесса.
const (
	// ExitOK - все команды выполнены без ошибок JSON-RPC.
	ExitOK = 0
	// ExitError - хотя бы один ответ содержит ошибку (или не удалось открыть БД).
	ExitError = 1
	// ExitUsage - неверные ключи запуска или не удалось прочитать команду.
	ExitUsage = 2
)

// Options - ключи запуска в режиме командной строки.
type Options struct {
	// DB - путь к файлу БД; пусто - БД не открывается.
	DB string
	// Exec - текст команды JSON-RPC.
	Exec string
	// ExecFile - файл с командой JSON-RPC; "-" - stdin.
	ExecFile string
	// Pretty - выводить JSON с отступами.
	Pretty bool
}

// Handler - диспетчер JSON-RPC (jsonrpc.Server).
type Handler interface {
	Handle(ctx context.Context, raw []byte) []byte
}

// Env - окружение запуска.
type Env struct {
	// Open открывает БД по пути.
	Open func(ctx context.Context, path string) error
	// RPC выполняет запросы.
	RPC    Handler
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// IsCLI сообщает, запрошен ли режим командной строки: в аргументах есть ключ команды.
func IsCLI(args []string) bool {
	for _, a := range args {
		name := strings.TrimLeft(a, "-")
		if name == a {
			continue
		}
		name, _, _ = strings.Cut(name, "=")
		switch name {
		case "exec", "exec-file", "db", "pretty", "h", "help":
			return true
		}
	}
	return false
}

// Parse разбирает ключи запуска (без имени программы).
func Parse(args []string, stderr io.Writer) (Options, error) {
	var o Options
	fs := flag.NewFlagSet("ledger-it", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.DB, "db", "", "path to the database file to open")
	fs.StringVar(&o.Exec, "exec", "", "JSON-RPC 2.0 request (object or array of objects)")
	fs.StringVar(&o.ExecFile, "exec-file", "", "file with a JSON-RPC 2.0 request; \"-\" reads stdin")
	fs.BoolVar(&o.Pretty, "pretty", false, "indent the JSON output")
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: ledger-it [-db FILE] (-exec JSON | -exec-file FILE) [-pretty]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if (o.Exec == "") == (o.ExecFile == "") {
		return o, errors.New("exactly one of -exec or -exec-file is required")
	}
	return o, nil
}

// Main разбирает ключи, выполняет команды и возвращает код возврата процесса.
func Main(ctx context.Context, args []string, env Env) int {
	o, err := Parse(args, env.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return ExitOK
	}
	if err != nil {
		_, _ = fmt.Fprintln(env.Stderr, "error:", err)
		return ExitUsage
	}
	return Run(ctx, o, env)
}

// Run выполняет команду: открывает БД (если задана), передает запрос диспетчеру и печатает ответ.
// Массив запросов выполняется по очереди, ответы печатаются массивом (уведомления без ответа пропускаются).
func Run(ctx context.Context, o Options, env Env) int {
	raw, err := readCommand(o, env.Stdin)
	if err != nil {
		_, _ = fmt.Fprintln(env.Stderr, "error:", err)
		return ExitUsage
	}
	if o.DB != "" {
		if err = env.Open(ctx, o.DB); err != nil {
			// Ответ - всегда JSON: ошибку открытия БД отдаем как ответ JSON-RPC без id.
			write(env.Stdout, errorResponse(jsonrpc.CodeApplication, err.Error()), o.Pretty)
			return ExitError
		}
	}
	var reqs []json.RawMessage
	batch := false
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		if err = json.Unmarshal(t, &reqs); err != nil {
			write(env.Stdout, errorResponse(jsonrpc.CodeParseError, "Parse error"), o.Pretty)
			return ExitError
		}
		batch = true
	} else {
		reqs = []json.RawMessage{raw}
	}
	code := ExitOK
	outs := make([]json.RawMessage, 0, len(reqs))
	for _, r := range reqs {
		out := env.RPC.Handle(ctx, r)
		if out == nil {
			continue
		}
		if hasError(out) {
			code = ExitError
		}
		outs = append(outs, out)
	}
	switch {
	case batch:
		b, _ := json.Marshal(outs)
		write(env.Stdout, b, o.Pretty)
	case len(outs) == 1:
		write(env.Stdout, outs[0], o.Pretty)
	}
	return code
}

// readCommand читает текст команды из ключа или файла.
func readCommand(o Options, stdin io.Reader) ([]byte, error) {
	if o.ExecFile == "" {
		return []byte(o.Exec), nil
	}
	if o.ExecFile == "-" {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return b, nil
	}
	b, err := os.ReadFile(o.ExecFile)
	if err != nil {
		return nil, fmt.Errorf("read command file: %w", err)
	}
	return b, nil
}

// hasError проверяет, что ответ содержит поле error.
func hasError(resp []byte) bool {
	var m struct {
		Error json.RawMessage `json:"error"`
	}
	return json.Unmarshal(resp, &m) != nil || len(m.Error) > 0
}

func errorResponse(code int, msg string) []byte {
	b, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"error":   jsonrpc.Error{Code: code, Message: msg},
		"id":      nil,
	})
	return b
}

// write печатает JSON с переводом строки; при pretty - с отступами.
func write(w io.Writer, b []byte, pretty bool) {
	if pretty {
		var buf bytes.Buffer
		if json.Indent(&buf, b, "", "  ") == nil {
			b = buf.Bytes()
		}
	}
	_, _ = w.Write(append(b, '\n'))
}
