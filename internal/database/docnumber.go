package database

// docNumberCond возвращает условие фильтра по номеру документа и его аргументы: номер - id документа (столбец idCol),
// ищется как подстрока десятичной записи id. Пустой номер - без ограничения. Значение передается параметром;
// полный просмотр таблицы допустим: списки документов небольшие.
func docNumberCond(idCol, number string) (cond string, args []any) {
	return `(? = '' OR instr(CAST(` + idCol + ` AS TEXT), ?) > 0)`, []any{number, number}
}
