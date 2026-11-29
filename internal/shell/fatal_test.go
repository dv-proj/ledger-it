package shell

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/database/dbtest"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// errSeed - ошибка заполнения перечислений, как ее возвращает сервис БД.
var errSeed = fmt.Errorf("%w: no free label for item_type %q", database.ErrDictionaryFill, "service")

// seedFailDB - БД, у которой открытие и создание завершаются ошибкой заполнения перечислений.
type seedFailDB struct{ *database.Service }

func (*seedFailDB) Open(context.Context, database.Path, database.Options) error { return errSeed }

func (*seedFailDB) Create(context.Context, database.Path, database.CreateParams,
	database.Options) ([]ledger.Violation, error) {
	return nil, errSeed
}

// fatalCalls подключает к оболочке обработчик фатальной ошибки и возвращает переданные ему сообщения.
func (e *testEnv) fatalCalls() *[]string {
	var calls []string
	e.shell.SetFatalHandler(func(msg string) { calls = append(calls, msg) })
	return &calls
}

func TestFatalMessage(t *testing.T) {
	if _, ok := FatalMessage("en_US", errors.New("boom")); ok {
		t.Error("ordinary error is fatal")
	}
	msg, ok := FatalMessage("ru_RU", fmt.Errorf("open database: %w", errSeed))
	if !ok || !strings.HasPrefix(msg, "Не удалось дополнить перечисления базы данных: ") ||
		!strings.Contains(msg, "no free label") || strings.Contains(msg, "{error}") {
		t.Errorf("message = %q, %v", msg, ok)
	}
	if msg, _ = FatalMessage("en_US", errSeed); !strings.HasSuffix(msg, "The application will be closed.") {
		t.Errorf("en message = %q", msg)
	}
}

func TestFatalOnSeedFailure(t *testing.T) {
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = "/x/a.ledgerit" })
	env.shell.db = &seedFailDB{Service: database.New()}
	calls := env.fatalCalls()
	env.shell.OpenLastDatabase(env.ctx)
	if err := env.shell.OpenDatabase(env.ctx, "/x/b.ledgerit"); !errors.Is(err, database.ErrDictionaryFill) {
		t.Errorf("open: err = %v", err)
	}
	if _, _, err := env.shell.CreateDatabase(env.ctx, "/x/c.ledgerit", dbtest.Params()); !errors.Is(err, database.ErrDictionaryFill) {
		t.Errorf("create: err = %v", err)
	}
	if len(*calls) != 3 {
		t.Fatalf("fatal calls = %q, want 3", *calls)
	}
	for _, msg := range *calls {
		if !strings.Contains(msg, "no free label") || !strings.Contains(msg, "will be closed") {
			t.Errorf("fatal message = %q", msg)
		}
	}
}

func TestNoFatalOnOrdinaryError(t *testing.T) {
	env := newTestEnv(t, func(s *appstate.State) { s.DBPath = "/x/a.ledgerit" })
	env.shell.db = &failingDB{Service: database.New()}
	calls := env.fatalCalls()
	env.shell.OpenLastDatabase(env.ctx)
	if err := env.shell.OpenDatabase(env.ctx, "/x/b.ledgerit"); err == nil {
		t.Error("open: no error")
	}
	if len(*calls) != 0 {
		t.Errorf("fatal calls = %q, want none", *calls)
	}
	// Без обработчика фатальная ошибка только пишется в лог.
	env.shell.db = &seedFailDB{Service: database.New()}
	env.shell.SetFatalHandler(nil)
	if err := env.shell.OpenDatabase(env.ctx, "/x/b.ledgerit"); !errors.Is(err, database.ErrDictionaryFill) {
		t.Errorf("open without handler: err = %v", err)
	}
}
