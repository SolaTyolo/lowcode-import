# Excel 导入 PostgreSQL/Supabase - 常用命令
# 使用前可复制 .env.example 为 .env 并设置 DATABASE_URL、PORT 等

BINARY := bin/server
MAIN   := ./cmd/server
PORT   ?= 3001

.PHONY: run start build clean dev

# 启动服务（若有 .env 会自动加载）
run:
	@if [ -f .env ]; then set -a && . ./.env && set +a; fi; go run $(MAIN)

# 同 run，别名
start: run

# 编译到 bin/server
build:
	@mkdir -p bin
	go build -o $(BINARY) $(MAIN)
	@echo "built: $(BINARY)"

# 编译并启动
build-run: build
	@if [ -f .env ]; then set -a && . ./.env && set +a; fi; ./$(BINARY)

# 清理编译产物
clean:
	rm -rf bin/

# 仅编译检查（不写文件）
check:
	go build -o /dev/null $(MAIN)

# 运行示例库初始化 SQL（需已设置 DATABASE_URL，且已安装 psql）
# 用法: make setup-db 或 DATABASE_URL=... make setup-db
setup-db:
	@if [ -z "$$DATABASE_URL" ]; then echo "请设置 DATABASE_URL"; exit 1; fi
	psql "$$DATABASE_URL" -f scripts/init-db.sql
