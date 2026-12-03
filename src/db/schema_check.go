package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

var ErrRequiredSchemaMissing = errors.New("db: required schema is missing")

func postMigrationSchemaCheck(ctx context.Context, handle Handle) error {
	expected := expectedSchema()
	var missing []string
	for table, columns := range expected {
		var found string
		if err := handle.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&found); err != nil {
			if err == sql.ErrNoRows {
				missing = append(missing, "table "+table)
				continue
			}
			return fmt.Errorf("inspect schema table %s: %w", table, err)
		}
		quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
		rows, err := handle.QueryContext(ctx, "PRAGMA table_info("+quoted+")")
		if err != nil {
			return fmt.Errorf("inspect schema columns for %s: %w", table, err)
		}
		present := make(map[string]bool)
		for rows.Next() {
			var cid, notNull, primaryKey int
			var name, columnType string
			var defaultValue sql.NullString
			if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
				_ = rows.Close()
				return fmt.Errorf("read schema columns for %s: %w", table, err)
			}
			present[name] = true
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read schema columns for %s: %w", table, err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("close schema columns for %s: %w", table, err)
		}
		for column := range columns {
			if !present[column] {
				missing = append(missing, "column "+table+"."+column)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("%w: %s", ErrRequiredSchemaMissing, strings.Join(missing, ", "))
}

func expectedSchema() map[string]map[string]struct{} {
	expected := make(map[string]map[string]struct{})
	for _, statement := range createStatements {
		upper := strings.ToUpper(strings.TrimSpace(statement))
		if !strings.HasPrefix(upper, "CREATE TABLE IF NOT EXISTS ") {
			continue
		}
		nameStart := len("CREATE TABLE IF NOT EXISTS ")
		open := strings.Index(statement[nameStart:], "(")
		if open < 0 {
			continue
		}
		table := strings.TrimSpace(statement[nameStart : nameStart+open])
		definitions, ok := splitTableDefinitions(statement, nameStart+open)
		if !ok {
			continue
		}
		columns := expected[table]
		if columns == nil {
			columns = make(map[string]struct{})
			expected[table] = columns
		}
		for _, definition := range definitions {
			words := strings.Fields(strings.TrimSpace(definition))
			if len(words) == 0 {
				continue
			}
			name := strings.Trim(words[0], `"`+"`"+"[]")
			switch strings.ToUpper(name) {
			case "PRIMARY", "FOREIGN", "UNIQUE", "CHECK", "CONSTRAINT":
				continue
			}
			columns[name] = struct{}{}
		}
	}
	for _, statement := range schemaUpdates {
		words := strings.Fields(strings.TrimSpace(statement))
		if len(words) < 6 || !strings.EqualFold(words[0], "ALTER") || !strings.EqualFold(words[1], "TABLE") || !strings.EqualFold(words[3], "ADD") || !strings.EqualFold(words[4], "COLUMN") {
			continue
		}
		columns := expected[words[2]]
		if columns == nil {
			columns = make(map[string]struct{})
			expected[words[2]] = columns
		}
		columns[strings.Trim(words[5], `"`+"`"+"[]")] = struct{}{}
	}
	return expected
}

func splitTableDefinitions(statement string, open int) ([]string, bool) {
	depth, start := 1, open+1
	var quote byte
	var definitions []string
	for index := open + 1; index < len(statement); index++ {
		current := statement[index]
		if quote != 0 {
			if current == quote {
				if index+1 < len(statement) && statement[index+1] == quote {
					index++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch current {
		case '\'', '"', '`':
			quote = current
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				definitions = append(definitions, statement[start:index])
				return definitions, true
			}
		case ',':
			if depth == 1 {
				definitions = append(definitions, statement[start:index])
				start = index + 1
			}
		}
	}
	return nil, false
}
