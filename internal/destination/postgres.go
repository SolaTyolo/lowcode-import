package destination

import (
	"os"

	"excel-to-postgres-import/internal/db"
)

func init() {
	Register("postgres", NewPostgresDriver)
}

// NewPostgresDriver 从环境变量创建 Postgres 驱动
// 使用 DATABASE_URL 或 POSTGRES_DATABASE_URL，均未设置时使用默认 localhost
func NewPostgresDriver() (Driver, error) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = os.Getenv("POSTGRES_DATABASE_URL")
	}
	if connStr == "" {
		connStr = "postgresql://localhost:5432/postgres?sslmode=disable"
	}
	return db.New(connStr)
}
