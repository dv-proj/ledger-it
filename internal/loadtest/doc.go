// Package loadtest - ручной нагрузочный тест: история использования приложения за несколько лет на настоящей БД SQLite
// через сервисный слой. Тест собирается только с тегом loadtest (task loadtest) и в обычные запуски (task test,
// task check, CI) не входит; подробности - в docs/development.ru.md, раздел «Нагрузочный тест».
package loadtest
