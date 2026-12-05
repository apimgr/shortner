package db

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
)

func encryptMirrorSecret(key []byte, value string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(value), nil)
	return "enc:v1:" + base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptMirrorSecret(key []byte, value string) (string, error) {
	if !strings.HasPrefix(value, "enc:v1:") {
		return "", errors.New("db: mirrored secret is not encrypted")
	}
	sealed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "enc:v1:"))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(sealed) < aead.NonceSize() {
		return "", errors.New("db: encrypted mirrored secret is truncated")
	}
	nonce, ciphertext := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func prepareMirrorJournal(ctx context.Context, local *Store) error {
	if _, err := local.w.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS mirror_control (id INTEGER PRIMARY KEY CHECK(id=1), suppress INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return err
	}
	if _, err := local.w.ExecContext(ctx, `INSERT INTO mirror_control(id,suppress) VALUES(1,0) ON CONFLICT(id) DO NOTHING`); err != nil {
		return err
	}
	if _, err := local.w.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS mirror_journal (seq INTEGER PRIMARY KEY AUTOINCREMENT, table_name TEXT NOT NULL, row_key TEXT NOT NULL, op TEXT NOT NULL CHECK(op IN ('insert','update','delete')), row_data TEXT NOT NULL, base_updated_at TEXT, base_row TEXT, written_at TEXT NOT NULL)`); err != nil {
		return err
	}
	if !sqliteColumnExists(ctx, local.r, "mirror_journal", "base_row") {
		if _, err := local.w.ExecContext(ctx, `ALTER TABLE mirror_journal ADD COLUMN base_row TEXT`); err != nil {
			return err
		}
	}
	for _, table := range cacheTables {
		columns, keys, err := sqliteTableColumns(ctx, local.r, table)
		if err != nil {
			return err
		}
		if len(columns) == 0 || len(keys) == 0 {
			continue
		}
		if err := installJournalTriggers(ctx, local.w, table, columns, keys); err != nil {
			return err
		}
	}
	return nil
}

func installJournalTriggers(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, table string, columns, keys []string) error {
	quotedTable := quoteSQLIdentifier(table)
	if table == "app_secrets" {
		for _, operation := range []string{"INSERT", "UPDATE", "DELETE"} {
			name := quoteSQLIdentifier("mirror_secrets_readonly_" + strings.ToLower(operation))
			statement := `CREATE TRIGGER IF NOT EXISTS ` + name + ` BEFORE ` + operation + ` ON ` + quotedTable + ` WHEN (SELECT suppress FROM mirror_control WHERE id=1)=0 BEGIN SELECT RAISE(ABORT,'db: secret writes are unavailable while the remote database is down'); END`
			if _, err := exec.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("db: protect mirrored secrets: %w", err)
			}
		}
	}
	var hasUpdated bool
	for _, column := range columns {
		if column == "updated_at" {
			hasUpdated = true
		}
	}
	for _, operation := range []string{"insert", "update", "delete"} {
		trigger := "mirror_journal_" + table + "_" + operation
		if _, err := exec.ExecContext(ctx, `DROP TRIGGER IF EXISTS `+quoteSQLIdentifier(trigger)); err != nil {
			return err
		}
		prefix := "NEW"
		if operation == "delete" {
			prefix = "OLD"
		}
		jsonCols := make([]string, 0, len(columns)*2)
		for _, column := range columns {
			quoted := quoteSQLIdentifier(column)
			jsonCols = append(jsonCols, "'"+strings.ReplaceAll(column, "'", "''")+"'")
			jsonCols = append(jsonCols, "CASE WHEN typeof("+prefix+"."+quoted+")='blob' THEN json_object('__blob_hex',hex("+prefix+"."+quoted+")) ELSE "+prefix+"."+quoted+" END")
		}
		keyCols := make([]string, 0, len(keys)*2)
		for _, key := range keys {
			keyCols = append(keyCols, "'"+strings.ReplaceAll(key, "'", "''")+"'")
			keyCols = append(keyCols, prefix+"."+quoteSQLIdentifier(key))
		}
		base := "NULL"
		baseRow := "NULL"
		if operation != "insert" && hasUpdated {
			base = "CAST(OLD." + quoteSQLIdentifier("updated_at") + " AS TEXT)"
		}
		if operation != "insert" {
			oldCols := make([]string, 0, len(columns)*2)
			for _, column := range columns {
				quoted := quoteSQLIdentifier(column)
				oldCols = append(oldCols, "'"+strings.ReplaceAll(column, "'", "''")+"'")
				oldCols = append(oldCols, "CASE WHEN typeof(OLD."+quoted+")='blob' THEN json_object('__blob_hex',hex(OLD."+quoted+")) ELSE OLD."+quoted+" END")
			}
			baseRow = "json_object(" + strings.Join(oldCols, ",") + ")"
		}
		statement := `CREATE TRIGGER ` + quoteSQLIdentifier(trigger) + ` AFTER ` + strings.ToUpper(operation) + ` ON ` + quotedTable + ` WHEN (SELECT suppress FROM mirror_control WHERE id=1)=0 BEGIN INSERT INTO mirror_journal(table_name,row_key,op,row_data,base_updated_at,base_row,written_at) VALUES('` + strings.ReplaceAll(table, "'", "''") + `',json_object(` + strings.Join(keyCols, ",") + `),'` + operation + `',json_object(` + strings.Join(jsonCols, ",") + `),` + base + `,` + baseRow + `,strftime('%Y-%m-%dT%H:%M:%fZ','now')); END`
		if _, err := exec.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("db: create mirror journal trigger for %s: %w", table, err)
		}
	}
	return nil
}

func sqliteColumnExists(ctx context.Context, db *sql.DB, table, column string) bool {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+quoteSQLIdentifier(table)+`)`)
	if err != nil {
		return false
	}
	exists := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &defaultValue, &pk); err != nil {
			_ = rows.Close()
			return false
		}
		if name == column {
			exists = true
			break
		}
	}
	if rows.Err() != nil {
		_ = rows.Close()
		return false
	}
	if err := rows.Close(); err != nil {
		return false
	}
	return exists
}

type journalEntry struct {
	seq     int64
	table   string
	key     string
	op      string
	data    string
	base    sql.NullString
	baseRow sql.NullString
}

func (c *readCache) replayJournal(ctx context.Context, remote *sql.DB) error {
	allowed := make(map[string]bool, len(cacheTables))
	for _, table := range cacheTables {
		allowed[table] = true
	}
	for {
		c.journalMu.Lock()
		var entry journalEntry
		err := c.db.QueryRowContext(ctx, `SELECT seq,table_name,row_key,op,row_data,base_updated_at,base_row FROM mirror_journal ORDER BY seq LIMIT 1`).Scan(&entry.seq, &entry.table, &entry.key, &entry.op, &entry.data, &entry.base, &entry.baseRow)
		if errors.Is(err, sql.ErrNoRows) {
			c.journalMu.Unlock()
			return nil
		}
		if err != nil {
			c.journalMu.Unlock()
			return err
		}
		if !allowed[entry.table] {
			c.journalMu.Unlock()
			return fmt.Errorf("db: journal contains unsupported table %q", entry.table)
		}
		c.journalMu.Unlock()
		applied, err := replayJournalEntry(ctx, remote, c.writer, entry, func(table, rowKey, localStamp, remoteStamp string) {
			c.outageConflicts.Add(1)
			c.recoveryMu.RLock()
			hook := c.conflictHook
			c.recoveryMu.RUnlock()
			if hook != nil {
				hook(table, rowKey, localStamp, remoteStamp)
			}
		})
		if err != nil {
			return fmt.Errorf("db: replay mirror journal entry %d for %s: %w", entry.seq, entry.table, err)
		}
		c.journalMu.Lock()
		if applied {
			c.outageReplayed.Add(1)
		}
		if _, err := c.writer.ExecContext(ctx, `DELETE FROM mirror_journal WHERE seq=?`, entry.seq); err != nil {
			c.journalMu.Unlock()
			return fmt.Errorf("db: remove replayed mirror journal entry %d: %w", entry.seq, err)
		}
		c.journalMu.Unlock()
	}
}

func replayJournalEntry(ctx context.Context, remote, local *sql.DB, entry journalEntry, onConflict func(string, string, string, string)) (bool, error) {
	columns, keys, err := sqliteTableColumns(ctx, local, entry.table)
	if err != nil || len(keys) == 0 {
		return false, fmt.Errorf("db: journal schema unavailable for %s", entry.table)
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(entry.data), &row); err != nil {
		return false, fmt.Errorf("db: invalid mirror journal row for %s", entry.table)
	}
	for name, value := range row {
		if marker, ok := value.(map[string]any); ok {
			if encoded, ok := marker["__blob_hex"].(string); ok {
				decoded, err := hex.DecodeString(encoded)
				if err != nil {
					return false, fmt.Errorf("db: invalid mirror journal blob for %s.%s", entry.table, name)
				}
				row[name] = decoded
			}
		}
	}
	var keyValues map[string]any
	if err := json.Unmarshal([]byte(entry.key), &keyValues); err != nil {
		return false, fmt.Errorf("db: invalid mirror journal key for %s", entry.table)
	}
	remoteTx, err := remote.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = remoteTx.Rollback()
		}
	}()
	apply := true
	conflict := false
	remoteStamp := ""
	var updatedAtColumn bool
	for _, column := range columns {
		if column == "updated_at" {
			updatedAtColumn = true
		}
	}
	where := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys))
	for _, key := range keys {
		value, ok := keyValues[key]
		if !ok {
			return false, fmt.Errorf("db: mirror journal key omits %s", key)
		}
		where = append(where, quoteSQLIdentifier(key)+"=?")
		args = append(args, value)
	}
	if entry.op == "insert" {
		if updatedAtColumn {
			var value any
			err := remoteTx.QueryRowContext(ctx, `SELECT updated_at FROM `+quoteSQLIdentifier(entry.table)+` WHERE `+strings.Join(where, " AND "), args...).Scan(&value)
			if err == nil {
				apply, conflict, remoteStamp = false, true, fmt.Sprint(value)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return false, err
			}
		} else {
			var found int
			err := remoteTx.QueryRowContext(ctx, `SELECT 1 FROM `+quoteSQLIdentifier(entry.table)+` WHERE `+strings.Join(where, " AND "), args...).Scan(&found)
			if err == nil {
				apply, conflict = false, true
			} else if !errors.Is(err, sql.ErrNoRows) {
				return false, err
			}
		}
	} else if updatedAtColumn {
		var value any
		err := remoteTx.QueryRowContext(ctx, `SELECT updated_at FROM `+quoteSQLIdentifier(entry.table)+` WHERE `+strings.Join(where, " AND "), args...).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			apply = false
			conflict = true
			remoteStamp = "missing"
		} else if err != nil {
			return false, err
		} else {
			remoteStamp = fmt.Sprint(value)
			if !entry.base.Valid || remoteStamp != entry.base.String {
				apply = false
				conflict = true
			}
		}
	} else {
		var base map[string]any
		if !entry.baseRow.Valid || json.Unmarshal([]byte(entry.baseRow.String), &base) != nil {
			return false, fmt.Errorf("db: mirror journal base row is missing or invalid for %s", entry.table)
		}
		decodeJournalBlobs(base)
		query := `SELECT ` + strings.Join(quoteSQLIdentifiers(columns), ",") + ` FROM ` + quoteSQLIdentifier(entry.table) + ` WHERE ` + strings.Join(where, " AND ")
		destinations := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range destinations {
			pointers[i] = &destinations[i]
		}
		queryErr := remoteTx.QueryRowContext(ctx, query, args...).Scan(pointers...)
		if errors.Is(queryErr, sql.ErrNoRows) {
			apply, conflict, remoteStamp = false, true, "missing"
		} else if queryErr != nil {
			return false, queryErr
		} else {
			remoteRow := make(map[string]any, len(columns))
			for i, column := range columns {
				remoteRow[column] = destinations[i]
			}
			if !journalRowsEqual(columns, base, remoteRow) {
				apply, conflict = false, true
			}
		}
	}
	if apply {
		if entry.op == "delete" {
			if _, err := remoteTx.ExecContext(ctx, `DELETE FROM `+quoteSQLIdentifier(entry.table)+` WHERE `+strings.Join(where, " AND "), args...); err != nil {
				return false, err
			}
		} else {
			if err := upsertJournalRow(ctx, remoteTx, entry.table, columns, keys, row); err != nil {
				return false, err
			}
		}
	}
	if err := remoteTx.Commit(); err != nil {
		return false, err
	}
	committed = true
	if conflict && onConflict != nil {
		localStamp := ""
		if value, ok := row["updated_at"]; ok && value != nil {
			localStamp = fmt.Sprint(value)
		}
		onConflict(entry.table, entry.key, localStamp, remoteStamp)
	}
	return apply, nil
}

func decodeJournalBlobs(row map[string]any) {
	for name, value := range row {
		if marker, ok := value.(map[string]any); ok {
			if encoded, ok := marker["__blob_hex"].(string); ok {
				decoded, err := hex.DecodeString(encoded)
				if err == nil {
					row[name] = decoded
				}
			}
		}
	}
}

func journalRowsEqual(columns []string, expected, actual map[string]any) bool {
	for _, column := range columns {
		left, leftOK := expected[column]
		right, rightOK := actual[column]
		if !leftOK || !rightOK || !journalValueEqual(left, right) {
			return false
		}
	}
	return true
}

func journalValueEqual(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	if l, ok := left.(float64); ok {
		switch r := right.(type) {
		case int64:
			return l == float64(r)
		case int:
			return l == float64(r)
		case float64:
			return math.Abs(l-r) < 1e-9
		}
	}
	return reflect.DeepEqual(left, right)
}

func upsertJournalRow(ctx context.Context, tx *sql.Tx, table string, columns, keys []string, row map[string]any) error {
	quoted := make([]string, 0, len(columns))
	marks := make([]string, 0, len(columns))
	values := make([]any, 0, len(columns))
	keySet := make(map[string]bool, len(keys))
	for _, key := range keys {
		keySet[key] = true
	}
	updates := make([]string, 0, len(columns)-len(keys))
	for _, column := range columns {
		value, exists := row[column]
		if !exists {
			return fmt.Errorf("db: mirror journal row omits %s.%s", table, column)
		}
		quoted = append(quoted, quoteSQLIdentifier(column))
		marks = append(marks, "?")
		values = append(values, value)
		if !keySet[column] {
			updates = append(updates, quoteSQLIdentifier(column)+"=excluded."+quoteSQLIdentifier(column))
		}
	}
	statement := `INSERT INTO ` + quoteSQLIdentifier(table) + ` (` + strings.Join(quoted, ",") + `) VALUES (` + strings.Join(marks, ",") + `) ON CONFLICT (` + strings.Join(quoteSQLIdentifiers(keys), ",") + `) DO UPDATE SET ` + strings.Join(updates, ",")
	_, err := tx.ExecContext(ctx, statement, values...)
	return err
}

func quoteSQLIdentifiers(values []string) []string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = quoteSQLIdentifier(value)
	}
	return quoted
}
