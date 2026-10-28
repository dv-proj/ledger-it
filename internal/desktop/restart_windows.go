package desktop

import (
	"fmt"
	"os"
	"os/exec"
)

// restartProcess запускает новый экземпляр приложения с теми же аргументами;
// текущий процесс после этого должен завершиться.
func restartProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("restart: %w", err)
	}

	cmd := exec.Command(exe, os.Args[1:]...) //nolint:gosec,noctx // перезапускается собственный исполняемый файл
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr

	if err = cmd.Start(); err != nil {
		return fmt.Errorf("restart: %w", err)
	}

	return nil
}
