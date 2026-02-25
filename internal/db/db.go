package db

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

func New(connString string) (*DB, error) {
	pool, err := pgxpool.New(context.Background(), connString)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(context.Background()); err != nil {
		return nil, err
	}
	return &DB{Pool: pool}, nil
}

func (d *DB) Close() {
	d.Pool.Close()
}

// TableInfo 表名与 schema
type TableInfo struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
}

func (d *DB) ListTables(ctx context.Context) ([]TableInfo, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY table_schema, table_name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TableInfo
	for rows.Next() {
		var t TableInfo
		if err := rows.Scan(&t.Schema, &t.Table); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ColumnInfo 列信息
type ColumnInfo struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable string `json:"nullable"`
}

func (d *DB) ListColumns(ctx context.Context, schema, table string) ([]ColumnInfo, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT column_name, data_type, is_nullable
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position
	`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ColumnInfo
	for rows.Next() {
		var c ColumnInfo
		if err := rows.Scan(&c.Name, &c.DataType, &c.Nullable); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// QualifiedName 返回 "schema"."table"
func QualifiedName(schema, table string) string {
	return fmt.Sprintf("%q.%q", schema, table)
}

// ColumnDef 用于自动建表
type ColumnDef struct {
	Name string `json:"name"`
	Type string `json:"type"` // text, int4, int8, numeric, bool, timestamptz 等
}

// CreateTableIfNotExists 表不存在时创建（列类型默认 text，主键为 id serial）
func (d *DB) CreateTableIfNotExists(ctx context.Context, schema, table string, columns []ColumnDef) error {
	quoted := QualifiedName(schema, table)
	// 检查存在
	var exists bool
	err := d.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = $1 AND table_name = $2
		)
	`, schema, table).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	// 若 schema 不存在则创建
	_, _ = d.Pool.Exec(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %q", schema))
	// 建表：仅映射列（Hevo 风格，表不存在则按列创建）
	if len(columns) == 0 {
		return nil
	}
	parts := make([]string, 0, len(columns))
	for _, c := range columns {
		typ := c.Type
		if typ == "" {
			typ = "text"
		}
		parts = append(parts, fmt.Sprintf("%q %s", c.Name, typ))
	}
	ddl := fmt.Sprintf("CREATE TABLE %s (%s)", quoted, strings.Join(parts, ", "))
	_, err = d.Pool.Exec(ctx, ddl)
	return err
}

// ExecInsert 单行插入（供 target 接口）
// returning 指定需要返回的列名（例如自增 id）；当 returning 为空时不返回任何列。
func (d *DB) ExecInsert(ctx context.Context, schema, table string, dbCols []string, rowArgs []interface{}, returning []string) (map[string]interface{}, error) {
	quoted := QualifiedName(schema, table)
	cols := strings.Join(quoteCols(dbCols), ", ")
	placeholders := make([]string, len(dbCols))
	for i := range dbCols {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	var query string
	if len(returning) > 0 {
		query = fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) RETURNING %s", quoted, cols, strings.Join(placeholders, ","), strings.Join(quoteCols(returning), ", "))
	} else {
		query = fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", quoted, cols, strings.Join(placeholders, ","))
	}
	if len(returning) == 0 {
		_, err := d.Pool.Exec(ctx, query, rowArgs...)
		return nil, err
	}
	row := d.Pool.QueryRow(ctx, query, rowArgs...)
	dest := make([]interface{}, len(returning))
	for i := range returning {
		dest[i] = new(interface{})
	}
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	out := make(map[string]interface{}, len(returning))
	for i, col := range returning {
		out[col] = *(dest[i].(*interface{}))
	}
	return out, nil
}

// ExecUpdate 单行更新（供 target 接口），返回影响行数
func (d *DB) ExecUpdate(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}) (int, error) {
	quoted := QualifiedName(schema, table)
	setParts := make([]string, 0)
	keyParts := make([]string, 0)
	pi := 1
	for _, c := range dbCols {
		isKey := false
		for _, k := range keyCols {
			if k == c {
				isKey = true
				break
			}
		}
		if isKey {
			keyParts = append(keyParts, fmt.Sprintf("%q=$%d", c, pi))
		} else {
			setParts = append(setParts, fmt.Sprintf("%q=$%d", c, pi))
		}
		pi++
	}
	query := fmt.Sprintf("UPDATE %s SET %s WHERE %s", quoted, strings.Join(setParts, ","), strings.Join(keyParts, " AND "))
	tag, err := d.Pool.Exec(ctx, query, rowArgs...)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// ExecUpsert 单行 upsert（先 insert，冲突则 update），返回是否为新插入以及可选返回列
func (d *DB) ExecUpsert(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}, returning []string) (created bool, returned map[string]interface{}, err error) {
	quoted := QualifiedName(schema, table)
	cols := strings.Join(quoteCols(dbCols), ", ")
	placeholders := make([]string, len(dbCols))
	for i := range dbCols {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	var query string
	if len(returning) > 0 {
		query = fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) RETURNING %s", quoted, cols, strings.Join(placeholders, ","), strings.Join(quoteCols(returning), ", "))
	} else {
		query = fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", quoted, cols, strings.Join(placeholders, ","))
	}
	if len(returning) == 0 {
		_, err = d.Pool.Exec(ctx, query, rowArgs...)
		if err == nil {
			return true, nil, nil
		}
	} else {
		row := d.Pool.QueryRow(ctx, query, rowArgs...)
		dest := make([]interface{}, len(returning))
		for i := range returning {
			dest[i] = new(interface{})
		}
		err = row.Scan(dest...)
		if err == nil {
			out := make(map[string]interface{}, len(returning))
			for i, col := range returning {
				out[col] = *(dest[i].(*interface{}))
			}
			return true, out, nil
		}
	}
	if !isConflict(err) {
		return false, nil, err
	}
	// 冲突则 update
	n, uerr := d.ExecUpdate(ctx, schema, table, dbCols, keyCols, rowArgs)
	if uerr != nil {
		return false, nil, uerr
	}
	_ = n
	// 更新路径目前不返回列
	return false, nil, nil
}

func quoteCols(cols []string) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = fmt.Sprintf("%q", c)
	}
	return out
}

func isConflict(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "duplicate") || strings.Contains(s, "unique") || strings.Contains(s, "23505")
}
