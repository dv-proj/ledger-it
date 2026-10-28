package appstate_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/desktop/appstate"
)

func TestLoadMissing(t *testing.T) {
	st, err := appstate.Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if !reflect.DeepEqual(st, appstate.State{}) {
		t.Fatalf("want empty state, got %+v", st)
	}
}

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	want := appstate.State{
		Window:     appstate.Window{X: -10, Y: 20, Width: 800, Height: 600, Maximised: true},
		WAL:        true,
		ExportPath: "/home/user/out/ledger-1-2.json",
		LastDB:     "/home/user/Деньги.db",
		Dialogs:    map[string]appstate.Size{"entry": {Width: 900, Height: 700}},
	}

	if err := appstate.Save(path, want); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := appstate.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadCorrupted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := appstate.Load(path); err == nil {
		t.Fatal("want error for corrupted state")
	}
}
