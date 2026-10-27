package desktop

import "github.com/dv-proj/ledger-it/internal/desktop/appstate"

// Размеры диалогов и ширины столбцов таблиц, измененные пользователем, хранятся в state.json.

// DialogSize — сохраненный размер диалога; нулевой — размер не сохранялся.
type DialogSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// DialogSize возвращает сохраненный размер диалога name (BaseDialog name).
func (a *App) DialogSize(name string) DialogSize {
	a.mu.Lock()
	defer a.mu.Unlock()

	s := a.state.Dialogs[name]

	return DialogSize{Width: s.Width, Height: s.Height}
}

// SaveDialogSize запоминает размер диалога name, измененный пользователем, и сразу пишет state.json;
// нулевой размер забывает сохраненный.
func (a *App) SaveDialogSize(name string, width, height int) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if width <= 0 || height <= 0 {
		delete(a.state.Dialogs, name)
	} else {
		if a.state.Dialogs == nil {
			a.state.Dialogs = map[string]appstate.Size{}
		}

		a.state.Dialogs[name] = appstate.Size{Width: width, Height: height}
	}

	a.saveStateLocked()
}

// ColumnWidths возвращает сохраненные ширины столбцов таблицы name: ключ столбца → ширина; пусто — не сохранялись.
func (a *App) ColumnWidths(name string) map[string]int {
	a.mu.Lock()
	defer a.mu.Unlock()

	res := map[string]int{}
	for k, w := range a.state.Columns[name] {
		res[k] = w
	}

	return res
}

// SaveColumnWidths запоминает ширины столбцов таблицы name, измененные пользователем, и сразу пишет state.json;
// пустой набор забывает сохраненные ширины.
func (a *App) SaveColumnWidths(name string, widths map[string]int) {
	a.mu.Lock()
	defer a.mu.Unlock()

	clean := map[string]int{}
	for k, w := range widths {
		if w > 0 {
			clean[k] = w
		}
	}

	if len(clean) == 0 {
		delete(a.state.Columns, name)
	} else {
		if a.state.Columns == nil {
			a.state.Columns = map[string]map[string]int{}
		}

		a.state.Columns[name] = clean
	}

	a.saveStateLocked()
}
