package desktop

import "log/slog"

// Режим журнала WAL — свойство окружения, а не данных: хранится в state.json (по умолчанию выключен) и действует
// на все открываемые БД. Смена переоткрывает текущую БД без перезапуска приложения.

// WAL сообщает, включён ли режим журнала WAL.
func (a *App) WAL() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.state.WAL
}

// SetWAL сохраняет режим журнала и переоткрывает текущую БД. Старое соединение закрывается до открытия нового:
// переключить journal_mode при втором открытом соединении нельзя. Ошибка переоткрытия показывается диалогом,
// БД остаётся закрытой.
func (a *App) SetWAL(on bool) {
	a.mu.Lock()
	if a.state.WAL == on {
		a.mu.Unlock()

		return
	}

	a.state.WAL = on
	path := a.status.Path

	var err error
	if path != "" {
		err = a.closeLocked()
	}

	a.saveStateLocked()
	a.mu.Unlock()

	if err != nil {
		slog.Error("close db for wal switch", "err", err)
	}

	if path == "" {
		return
	}

	if err = a.open(path); err != nil {
		a.notify()
		a.showError("native.openError", err)
	}
}
