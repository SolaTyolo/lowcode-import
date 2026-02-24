package destination

import (
	"context"

	"excel-to-postgres-import/internal/db"
)

// Driver 目标存储驱动接口：Postgres、Supabase 或后续扩展（如 MySQL、BigQuery 等）
// 由各驱动实现 ListTables/ListColumns 与 Exec Insert/Update/Upsert
type Driver interface {
	ListTables(ctx context.Context) ([]db.TableInfo, error)
	ListColumns(ctx context.Context, schema, table string) ([]db.ColumnInfo, error)
	CreateTableIfNotExists(ctx context.Context, schema, table string, columns []db.ColumnDef) error
	ExecInsert(ctx context.Context, schema, table string, dbCols []string, rowArgs []interface{}) error
	ExecUpdate(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}) (int, error)
	ExecUpsert(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}) (created bool, err error)
}
