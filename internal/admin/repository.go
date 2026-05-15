package admin

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

type BaseRepository struct {
	db      *sql.DB
	table   string
	fields  []FieldDefinition
	initErr error
}

func NewBaseRepository(db *sql.DB, table string, fields []FieldDefinition) BaseRepository {
	repo := BaseRepository{db: db, table: table}
	if !IsSafeIdentifier(table) {
		repo.initErr = fmt.Errorf("admin: unsafe table identifier %q", table)
		return repo
	}
	for _, field := range fields {
		if field.DBName == "" || IsSafeIdentifier(field.DBName) {
			repo.fields = append(repo.fields, field)
			continue
		}
		repo.initErr = fmt.Errorf("admin: unsafe column identifier %q", field.DBName)
		return repo
	}
	return repo
}

func (r BaseRepository) FindAll(ctx context.Context, limit, offset int, filters map[string]string) ([]map[string]any, error) {
	if r.initErr != nil {
		return nil, r.initErr
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	args := []any{}
	where := []string{}
	for key, value := range filters {
		if value == "" || !r.hasColumn(key) {
			continue
		}
		where = append(where, quoteIdent(key)+" = ?")
		args = append(args, value)
	}

	stmt := "SELECT * FROM " + quoteIdent(r.table)
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	stmt += " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()

	return scanRows(rows)
}

func (r BaseRepository) FindByID(ctx context.Context, id int64) (map[string]any, error) {
	if r.initErr != nil {
		return nil, r.initErr
	}
	rows, err := r.db.QueryContext(ctx, "SELECT * FROM "+quoteIdent(r.table)+" WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()

	results, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, sql.ErrNoRows
	}
	return results[0], nil
}

func (r BaseRepository) Create(ctx context.Context, data map[string]any) (int64, error) {
	if r.initErr != nil {
		return 0, r.initErr
	}
	columns, values, placeholders := r.writableData(data)
	if len(columns) == 0 {
		return 0, fmt.Errorf("admin: no writable columns for %s", r.table)
	}

	stmt := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", quoteIdent(r.table), strings.Join(columns, ", "), strings.Join(placeholders, ", "))
	result, err := r.db.ExecContext(ctx, stmt, values...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (r BaseRepository) Update(ctx context.Context, id int64, data map[string]any) error {
	if r.initErr != nil {
		return r.initErr
	}
	columns, values, _ := r.writableData(data)
	if len(columns) == 0 {
		return nil
	}

	assignments := make([]string, len(columns))
	for i, column := range columns {
		assignments[i] = column + " = ?"
	}
	values = append(values, id)
	_, err := r.db.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE id = ?", quoteIdent(r.table), strings.Join(assignments, ", ")), values...)
	return err
}

func (r BaseRepository) Delete(ctx context.Context, id int64) error {
	if r.initErr != nil {
		return r.initErr
	}
	_, err := r.db.ExecContext(ctx, "DELETE FROM "+quoteIdent(r.table)+" WHERE id = ?", id)
	return err
}

func (r BaseRepository) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	if r.initErr != nil {
		return nil, r.initErr
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	labelColumn := "id"
	for _, field := range r.fields {
		if field.Hidden || field.PrimaryKey {
			continue
		}
		if field.GoType == "string" || field.SQLiteType == "TEXT" {
			labelColumn = field.DBName
			break
		}
	}

	stmt := fmt.Sprintf("SELECT id, %s AS label FROM %s WHERE CAST(%s AS TEXT) LIKE ? ORDER BY %s LIMIT ?",
		quoteIdent(labelColumn), quoteIdent(r.table), quoteIdent(labelColumn), quoteIdent(labelColumn))
	rows, err := r.db.QueryContext(ctx, stmt, "%"+query+"%", limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()
	return scanRows(rows)
}

func (r BaseRepository) writableData(data map[string]any) ([]string, []any, []string) {
	columns := []string{}
	values := []any{}
	placeholders := []string{}
	for _, field := range r.fields {
		if field.PrimaryKey || field.Readonly || field.Hidden || field.DBName == "" {
			continue
		}
		if !IsSafeIdentifier(field.DBName) {
			continue
		}
		value, ok := data[field.DBName]
		if !ok {
			continue
		}
		columns = append(columns, quoteIdent(field.DBName))
		values = append(values, value)
		placeholders = append(placeholders, "?")
	}
	return columns, values, placeholders
}

func (r BaseRepository) hasColumn(column string) bool {
	if !IsSafeIdentifier(column) {
		return false
	}
	for _, field := range r.fields {
		if field.DBName == column {
			return true
		}
	}
	return false
}

func scanRows(rows *sql.Rows) ([]map[string]any, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var results []map[string]any
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, column := range columns {
			if b, ok := values[i].([]byte); ok {
				row[column] = string(b)
			} else {
				row[column] = values[i]
			}
		}
		results = append(results, row)
	}
	return results, rows.Err()
}

func quoteIdent(value string) string {
	if !IsSafeIdentifier(value) {
		return `""`
	}
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

var identifierRX = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func IsSafeIdentifier(value string) bool {
	return identifierRX.MatchString(value) && !strings.Contains(value, "\x00")
}
