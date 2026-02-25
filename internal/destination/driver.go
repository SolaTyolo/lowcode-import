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
	// ExecInsert 执行单行 INSERT，returning 指定需要返回的列名（例如自增 id）
	// 返回值 map 的 key 为列名，value 为对应列值；当 returning 为空时可返回 nil
	ExecInsert(ctx context.Context, schema, table string, dbCols []string, rowArgs []interface{}, returning []string) (map[string]interface{}, error)
	ExecUpdate(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}) (int, error)
	// ExecUpsert 执行单行 upsert，created 表示是否新插入；returning 同上
	ExecUpsert(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}, returning []string) (created bool, returned map[string]interface{}, err error)
}
