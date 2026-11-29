package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/cli"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
)

type testEnv struct {
	opened  []string
	openErr error
	stdout  bytes.Buffer
	stderr  bytes.Buffer
	env     cli.Env
}

func newTestEnv(t *testing.T, stdin string) *testEnv {
	t.Helper()
	srv := jsonrpc.NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.Register("test.Echo", func(_ context.Context, p json.RawMessage) (any, error) {
		return map[string]json.RawMessage{"params": p}, nil
	})
	srv.Register("test.Fail", func(context.Context, json.RawMessage) (any, error) {
		return nil, errors.New("boom")
	})
	e := &testEnv{}
	e.env = cli.Env{
		Open: func(_ context.Context, path string) error {
			e.opened = append(e.opened, path)
			return e.openErr
		},
		RPC:    srv,
		Stdin:  strings.NewReader(stdin),
		Stdout: &e.stdout,
		Stderr: &e.stderr,
	}
	return e
}

func (e *testEnv) run(args ...string) int {
	return cli.Main(context.Background(), args, e.env)
}

func TestIsCLI(t *testing.T) {
	cases := map[string]struct {
		args []string
		want bool
	}{
		"no args":      {nil, false},
		"exec":         {[]string{"-exec", "{}"}, true},
		"double dash":  {[]string{"--exec-file=x.json"}, true},
		"db only":      {[]string{"--db", "a.ledgerit"}, true},
		"foreign flag": {[]string{"-psn_0_123"}, false},
		"plain value":  {[]string{"exec"}, false},
	}
	for name, tc := range cases {
		if got := cli.IsCLI(tc.args); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestExecSuccess(t *testing.T) {
	e := newTestEnv(t, "")
	code := e.run("-db", "a.ledgerit", "-exec", `{"jsonrpc":"2.0","method":"test.Echo","params":{"x":1},"id":7}`)
	if code != cli.ExitOK {
		t.Fatalf("exit code %d, stderr %s", code, e.stderr.String())
	}
	if len(e.opened) != 1 || e.opened[0] != "a.ledgerit" {
		t.Errorf("opened %v", e.opened)
	}
	want := `{"jsonrpc":"2.0","result":{"params":{"x":1}},"id":7}` + "\n"
	if e.stdout.String() != want {
		t.Errorf("stdout %q, want %q", e.stdout.String(), want)
	}
}

func TestExecErrorResponse(t *testing.T) {
	e := newTestEnv(t, "")
	if code := e.run("-exec", `{"jsonrpc":"2.0","method":"test.Fail","id":1}`); code != cli.ExitError {
		t.Fatalf("exit code %d", code)
	}
	if len(e.opened) != 0 {
		t.Errorf("database must not be opened without -db: %v", e.opened)
	}
	if !strings.Contains(e.stdout.String(), `"message":"boom"`) {
		t.Errorf("stdout %s", e.stdout.String())
	}
}

func TestExecFileBatch(t *testing.T) {
	e := newTestEnv(t, "")
	path := filepath.Join(t.TempDir(), "cmd.json")
	body := `[{"jsonrpc":"2.0","method":"test.Echo","id":1},
		{"jsonrpc":"2.0","method":"test.Echo"},
		{"jsonrpc":"2.0","method":"test.Fail","id":2}]`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := e.run("-exec-file", path); code != cli.ExitError {
		t.Fatalf("exit code %d", code)
	}
	var out []map[string]json.RawMessage
	if err := json.Unmarshal(e.stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout is not a JSON array: %s", e.stdout.String())
	}
	if len(out) != 2 || string(out[0]["id"]) != "1" || string(out[1]["id"]) != "2" {
		t.Errorf("responses %s", e.stdout.String())
	}
}

func TestExecFileStdinPretty(t *testing.T) {
	e := newTestEnv(t, `{"jsonrpc":"2.0","method":"test.Echo","id":1}`)
	if code := e.run("-exec-file", "-", "-pretty"); code != cli.ExitOK {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(e.stdout.String(), "\n  \"jsonrpc\": \"2.0\"") {
		t.Errorf("stdout is not indented: %s", e.stdout.String())
	}
}

func TestOpenError(t *testing.T) {
	e := newTestEnv(t, "")
	e.openErr = errors.New("no such file")
	if code := e.run("-db", "x", "-exec", `{"jsonrpc":"2.0","method":"test.Echo","id":1}`); code != cli.ExitError {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(e.stdout.String(), "no such file") || !strings.Contains(e.stdout.String(), `"id":null`) {
		t.Errorf("stdout %s", e.stdout.String())
	}
}

func TestUsageErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	cases := map[string][]string{
		"no command":   {"-db", "a"},
		"both":         {"-exec", "{}", "-exec-file", "f"},
		"extra args":   {"-exec", "{}", "extra"},
		"unknown flag": {"-exec", "{}", "-bogus"},
		"missing file": {"-exec-file", missing},
	}
	for name, args := range cases {
		e := newTestEnv(t, "")
		if code := e.run(args...); code != cli.ExitUsage {
			t.Errorf("%s: exit code %d", name, code)
		}
		if e.stdout.Len() != 0 {
			t.Errorf("%s: stdout must be empty, got %s", name, e.stdout.String())
		}
	}
}

func TestHelp(t *testing.T) {
	e := newTestEnv(t, "")
	if code := e.run("-h"); code != cli.ExitOK {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(e.stderr.String(), "-exec-file") {
		t.Errorf("usage %s", e.stderr.String())
	}
}
