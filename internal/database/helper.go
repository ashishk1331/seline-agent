package database

import (
	"fmt"
	"slices"
	"strings"
)

func InsertQuery(table_name string, fields []string) string {
	columns := strings.Join(fields, ", ")
	placeholders := strings.Join(slices.Repeat([]string{"?"}, len(fields)), ", ")

	return fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		table_name, columns, placeholders,
	)
}

func SelectQuery(table_name string, fields []string) string {
	columns := strings.Join(fields, ", ")
	return fmt.Sprintf("SELECT %s FROM %s", columns, table_name)
}
