package admin

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type ColumnInfo struct {
	Name       string
	SQLiteType string
	GoType     string
	NotNull    bool
	PrimaryKey bool
}

type ForeignKeyInfo struct {
	FromTable string
	From      string
	ToTable   string
	To        string
}

func InspectTable(ctx context.Context, db *sql.DB, table string) ([]ColumnInfo, error) {
	if !IsSafeIdentifier(table) {
		return nil, fmt.Errorf("admin: unsafe table identifier %q", table)
	}
	rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", quoteIdent(table)))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()

	var columns []ColumnInfo
	for rows.Next() {
		var cid int
		var name, sqliteType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &sqliteType, &notNull, &defaultValue, &pk); err != nil {
			return nil, err
		}
		columns = append(columns, ColumnInfo{
			Name:       name,
			SQLiteType: sqliteType,
			GoType:     SQLiteTypeToGo(sqliteType),
			NotNull:    notNull == 1,
			PrimaryKey: pk == 1,
		})
	}
	return columns, rows.Err()
}

func InspectForeignKeys(ctx context.Context, db *sql.DB, table string) ([]ForeignKeyInfo, error) {
	if !IsSafeIdentifier(table) {
		return nil, fmt.Errorf("admin: unsafe table identifier %q", table)
	}
	rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA foreign_key_list(%s)", quoteIdent(table)))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()

	var keys []ForeignKeyInfo
	for rows.Next() {
		var id, seq int
		var toTable, from, to, onUpdate, onDelete, match string
		if err := rows.Scan(&id, &seq, &toTable, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			return nil, err
		}
		keys = append(keys, ForeignKeyInfo{FromTable: table, From: from, ToTable: toTable, To: to})
	}
	return keys, rows.Err()
}

func SQLiteTypeToGo(sqliteType string) string {
	normalized := strings.ToUpper(sqliteType)
	switch {
	case strings.Contains(normalized, "INT"):
		return "int64"
	case strings.Contains(normalized, "DATE"), strings.Contains(normalized, "TIME"):
		return "time.Time"
	default:
		return "string"
	}
}
