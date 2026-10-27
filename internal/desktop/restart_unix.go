//go:build !windows

package desktop

import (
	"fmt"
	"os"
	"syscall"
)

// restartProcess заменяет текущий процесс новым экземпляром приложения
// с теми же аргументами и окружением. PID сохраняется, поэтому `wails dev`
// продолжает следить за приложением.
func restartProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("restart: %w", err)
	}

	//nolint:gosec // перезапускается собственный исполняемый файл
	if err = syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		return fmt.Errorf("restart: %w", err)
	}

	return nil
}
