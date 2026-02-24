# Supabase 配置（纯 REST API 模式）

Supabase 驱动**不使用 Postgres 连接串**，直接使用 **REST API**（PostgREST）。只需配置项目 URL 和 API Key。

## 1. 环境变量

在项目根目录 `.env` 或环境中设置：

```bash
DRIVER=supabase
SUPABASE_URL=https://你的项目ref.supabase.co
SUPABASE_SERVICE_ROLE_KEY=你的service_role密钥
PORT=3001
```

| 变量 | 说明 |
|------|------|
| `SUPABASE_URL` | 项目 URL，在 Dashboard 首页或 Settings → API 可见，形如 `https://xxxxxxxxxx.supabase.co` |
| `SUPABASE_SERVICE_ROLE_KEY` | **Service role** key（推荐，可绕过 RLS，用于服务端导入） |
| `SUPABASE_ANON_KEY` | 可选，若不用 service_role 可用 anon key（受 RLS 限制） |

**获取 API Key：** Dashboard → **Settings** → **API** → Project API keys → 复制 `service_role`（Secret）或 `anon`（Public）。

## 2. 配置示例

**.env 示例：**

```bash
DRIVER=supabase
SUPABASE_URL=https://abcdefghij.supabase.co
SUPABASE_SERVICE_ROLE_KEY=eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
PORT=3001
```

或直接导出后启动：

```bash
export DRIVER=supabase
export SUPABASE_URL=https://abcdefghij.supabase.co
export SUPABASE_SERVICE_ROLE_KEY=eyJ...
make run
```

## 3. 行为说明

- **List tables / List columns**：通过请求 Supabase 的 PostgREST OpenAPI 根路径（`GET /rest/v1/`）解析表与列信息。
- **Insert / Update / Upsert**：通过 REST 调用 `POST /rest/v1/{table}`、`PATCH /rest/v1/{table}?col=eq.val`、以及带 `Prefer: resolution=merge-duplicates` 的 POST 实现。
- **自动建表**：REST API 不支持 DDL，勾选「表不存在时自动创建」在 Supabase 驱动下会**忽略**（不会报错）。表需在 Supabase Dashboard 或 SQL Editor 中先创建。

## 4. 校验

1. 启动：`make run` 或 `go run ./cmd/server`。
2. 打开 http://localhost:3001，应显示 **当前驱动：Supabase**。
3. 上传 Excel 后，在映射步骤应能拉取到 Supabase 项目中的表与列，执行导入会通过 REST 写入该库。

## 5. 在 Supabase 中建表

在 Dashboard → **SQL Editor** 执行：

```sql
CREATE TABLE IF NOT EXISTS orders (
  id         BIGSERIAL PRIMARY KEY,
  order_no   TEXT,
  amount     NUMERIC(12,2),
  created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS products (
  id     BIGSERIAL PRIMARY KEY,
  sku    TEXT UNIQUE,
  name   TEXT,
  price  NUMERIC(12,2)
);
```

之后在导入流程中选择这些表即可。

## 6. 与 Postgres 驱动的区别

| 能力 | Postgres 驱动 | Supabase 驱动（REST） |
|------|----------------|------------------------|
| 配置 | `DATABASE_URL`（连接串） | `SUPABASE_URL` + `SUPABASE_SERVICE_ROLE_KEY` |
| 列表/列信息 | 直连 `information_schema` | 解析 PostgREST OpenAPI |
| Insert/Update/Upsert | 原生 SQL | REST API |
| 自动建表 | 支持 | 不支持（忽略） |
