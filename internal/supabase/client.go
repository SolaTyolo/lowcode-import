package supabase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"excel-to-postgres-import/internal/db"
)

// Client 使用 Supabase REST API（PostgREST），无需 Postgres 连接串
type Client struct {
	BaseURL    string // https://xxx.supabase.co
	APIKey     string // service_role 或 anon key
	HTTPClient *http.Client
}

// NewClient 创建 Supabase REST 客户端
func NewClient(baseURL, apiKey string) *Client {
	baseURL = strings.TrimSuffix(baseURL, "/")
	if apiKey == "" {
		return nil
	}
	return &Client{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		HTTPClient: http.DefaultClient,
	}
}

const restPrefix = "/rest/v1"

func (c *Client) restURL(path string) string {
	return c.BaseURL + restPrefix + path
}

func (c *Client) req(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.restURL(path), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("apikey", c.APIKey)
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// ListTables 从 PostgREST OpenAPI 根路径解析表列表
func (c *Client) ListTables(ctx context.Context) ([]db.TableInfo, error) {
	req, err := c.req(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/openapi+json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("supabase openapi: %s %s", resp.Status, string(body))
	}
	var spec struct {
		Paths map[string]interface{} `json:"paths"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&spec); err != nil {
		return nil, err
	}
	var out []db.TableInfo
	for p := range spec.Paths {
		p = strings.TrimPrefix(p, "/")
		if p == "" || strings.Contains(p, "(") || strings.HasPrefix(p, "rpc/") {
			continue
		}
		out = append(out, db.TableInfo{Schema: "public", Table: p})
	}
	return out, nil
}

// ListColumns 从 OpenAPI 的 definitions（Swagger2）或 components.schemas（OpenAPI3）解析列信息
func (c *Client) ListColumns(ctx context.Context, schema, table string) ([]db.ColumnInfo, error) {
	req, err := c.req(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/openapi+json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("supabase openapi: %s", resp.Status)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	// OpenAPI 3: components.schemas; Swagger 2: definitions
	var schemas map[string]struct {
		Properties map[string]struct {
			Type   string `json:"type"`
			Format string `json:"format"`
		} `json:"properties"`
	}
	if comp, ok := raw["components"]; ok {
		var c struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Type   string `json:"type"`
					Format string `json:"format"`
				} `json:"properties"`
			} `json:"schemas"`
		}
		if json.Unmarshal(comp, &c) == nil {
			schemas = c.Schemas
		}
	}
	if schemas == nil {
		if def, ok := raw["definitions"]; ok {
			json.Unmarshal(def, &schemas)
		}
	}
	if schemas == nil {
		return nil, fmt.Errorf("openapi: no components.schemas or definitions")
	}
	tableKey := table
	if _, ok := schemas[tableKey]; !ok {
		for k := range schemas {
			if strings.EqualFold(k, table) {
				tableKey = k
				break
			}
		}
	}
	s, ok := schemas[tableKey]
	if !ok {
		return nil, fmt.Errorf("table %s not in openapi schemas", table)
	}
	var out []db.ColumnInfo
	for name, prop := range s.Properties {
		dt := prop.Type
		if prop.Format != "" {
			dt = prop.Format
		}
		if dt == "" {
			dt = "string"
		}
		out = append(out, db.ColumnInfo{Name: name, DataType: dt, Nullable: "YES"})
	}
	return out, nil
}

// CreateTableIfNotExists REST 不支持 DDL，跳过
func (c *Client) CreateTableIfNotExists(ctx context.Context, schema, table string, columns []db.ColumnDef) error {
	return nil
}

// ExecInsert POST /rest/v1/{table}
// returning 指定需要从 Supabase 返回的列名；当为空时只检查成功与否
func (c *Client) ExecInsert(ctx context.Context, schema, table string, dbCols []string, rowArgs []interface{}, returning []string) (map[string]interface{}, error) {
	row := make(map[string]interface{})
	for i, col := range dbCols {
		if i < len(rowArgs) {
			row[col] = rowArgs[i]
		}
	}
	body, err := json.Marshal([]map[string]interface{}{row})
	if err != nil {
		return nil, err
	}
	path := "/" + table
	if schema != "" && schema != "public" {
		path = "/" + table
		// Supabase 多 schema 时用 Content-Profile
		// 这里先只支持 public
	}
	req, err := c.req(ctx, http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if schema != "" && schema != "public" {
		req.Header.Set("Content-Profile", schema)
		req.Header.Set("Accept-Profile", schema)
	}
	// 决定返回策略
	if len(returning) > 0 {
		req.Header.Set("Prefer", "return=representation")
	} else {
		req.Header.Set("Prefer", "return=minimal")
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != 201 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("supabase insert %s: %s %s", table, resp.Status, string(b))
	}
	if len(returning) == 0 {
		return nil, nil
	}
	var rows []map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// ExecUpdate PATCH /rest/v1/{table}?key=eq.value
func (c *Client) ExecUpdate(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}) (int, error) {
	// 构建 filter: key1=eq.val1&key2=eq.val2
	keyVals := make(map[string]interface{})
	for i, col := range dbCols {
		for _, k := range keyCols {
			if k == col && i < len(rowArgs) {
				keyVals[k] = rowArgs[i]
				break
			}
		}
	}
	params := url.Values{}
	for k, v := range keyVals {
		params.Set(k, "eq."+fmt.Sprint(v))
	}
	path := "/" + table
	if len(params) > 0 {
		path = path + "?" + params.Encode()
	}
	// 只 set 非 key 列
	setRow := make(map[string]interface{})
	for i, col := range dbCols {
		isKey := false
		for _, k := range keyCols {
			if k == col {
				isKey = true
				break
			}
		}
		if !isKey && i < len(rowArgs) {
			setRow[col] = rowArgs[i]
		}
	}
	body, err := json.Marshal(setRow)
	if err != nil {
		return 0, err
	}
	req, err := c.req(ctx, http.MethodPatch, path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	if schema != "" && schema != "public" {
		req.Header.Set("Content-Profile", schema)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != 204 {
		b, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("supabase update %s: %s %s", table, resp.Status, string(b))
	}
	return 1, nil
}

// ExecUpsert POST with Prefer: resolution=merge-duplicates
// created 表示是否为新插入；当 returning 非空时尝试返回一行记录
func (c *Client) ExecUpsert(ctx context.Context, schema, table string, dbCols []string, keyCols []string, rowArgs []interface{}, returning []string) (created bool, returned map[string]interface{}, err error) {
	row := make(map[string]interface{})
	for i, col := range dbCols {
		if i < len(rowArgs) {
			row[col] = rowArgs[i]
		}
	}
	body, err := json.Marshal([]map[string]interface{}{row})
	if err != nil {
		return false, nil, err
	}
	path := "/" + table
	req, err := c.req(ctx, http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		return false, nil, err
	}
	// 合并 duplicates，并根据是否需要返回数据设置 Prefer
	if len(returning) > 0 {
		req.Header.Set("Prefer", "resolution=merge-duplicates,return=representation")
	} else {
		req.Header.Set("Prefer", "resolution=merge-duplicates,return=minimal")
	}
	if schema != "" && schema != "public" {
		req.Header.Set("Content-Profile", schema)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return false, nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		created := resp.StatusCode == http.StatusCreated
		if len(returning) == 0 || resp.StatusCode == http.StatusNoContent {
			return created, nil, nil
		}
		var rows []map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
			return created, nil, err
		}
		if len(rows) == 0 {
			return created, nil, nil
		}
		return created, rows[0], nil
	default:
		b, _ := io.ReadAll(resp.Body)
		return false, nil, fmt.Errorf("supabase upsert %s: %s %s", table, resp.Status, string(b))
	}
}

