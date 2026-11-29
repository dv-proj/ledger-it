package shell

import (
	"errors"
	"strings"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/i18n"
)

// KeyEnumSeedFailed - ключ перевода объяснения, почему приложение закрывается: не удалось дополнить перечисления БД.
const KeyEnumSeedFailed = "error.enum_seed_failed"

// FatalHandler - реакция приложения на ошибку, после которой работать нельзя: показать пользователю объяснение
// message (на языке интерфейса) и закрыть приложение.
type FatalHandler func(message string)

// FatalMessage сообщает, что после ошибки err приложение должно закрыться (не удалось дополнить перечисления БД
// при создании или открытии), и возвращает объяснение на языке lang.
func FatalMessage(lang i18n.Lang, err error) (string, bool) {
	if !errors.Is(err, database.ErrDictionaryFill) {
		return "", false
	}
	return strings.ReplaceAll(i18n.T(lang, KeyEnumSeedFailed), "{error}", err.Error()), true
}

// SetFatalHandler задает реакцию на фатальную ошибку открытия или создания БД; nil - только запись в лог (например,
// в командной строке, где ошибка и так возвращается вызывающему).
func (s *Shell) SetFatalHandler(h FatalHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fatal = h
}

// checkFatal пишет фатальную ошибку err в лог и передает объяснение обработчику; прочие ошибки пропускает.
// Вызывается без захваченного s.mu: обработчик закрывает приложение, а закрытие обращается к оболочке.
func (s *Shell) checkFatal(err error) {
	s.mu.Lock()
	lang, h := s.state.Language, s.fatal
	s.mu.Unlock()
	msg, ok := FatalMessage(lang, err)
	if !ok {
		return
	}
	s.log.Error("failed to fill database enumerations, the application will close", "err", err)
	if h != nil {
		h(msg)
	}
}
