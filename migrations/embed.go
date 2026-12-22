// Package migrations содержит SQL-миграции схемы БД, встроенные в бинарник
package migrations

import "embed"

// FS содержит все файлы миграций (*.sql) для golang-migrate
//
//go:embed *.sql
var FS embed.FS
