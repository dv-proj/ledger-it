package ledger

// InheritedFlag - наследуемый признак счета ("вести по контрагентам", "денежный счет"): собственное значение
// "да"/"нет" либо "наследовать". Действующее значение - собственное либо ближайшего предка с заданным значением
// (если такого нет - "нет"); считается запросом по вложенным множествам и в БД не хранится.
type InheritedFlag int

const (
	// FlagInherit - значение берется у ближайшего предка с заданным значением (иначе "нет"); в БД NULL.
	FlagInherit InheritedFlag = iota
	// FlagYes - признак установлен; в БД 1.
	FlagYes
	// FlagNo - признак снят; в БД 0.
	FlagNo
)

// Valid сообщает, что значение одно из трех известных.
func (r InheritedFlag) Valid() bool { return r >= FlagInherit && r <= FlagNo }

// DBValue возвращает значение для столбца признака (counterparty_required, money_account): nil, 1 или 0.
func (r InheritedFlag) DBValue() any {
	switch r {
	case FlagYes:
		return 1
	case FlagNo:
		return 0
	}
	return nil
}

// InheritedFlagFromDB переводит значение столбца признака (null - NULL) в признак.
func InheritedFlagFromDB(value int64, null bool) InheritedFlag {
	switch {
	case null:
		return FlagInherit
	case value == 1:
		return FlagYes
	}
	return FlagNo
}
