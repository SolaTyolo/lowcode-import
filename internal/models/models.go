package models

// ColumnTransform 单列转换配置（Hevo-style）
type ColumnTransform struct {
	Kind         string `json:"kind"`         // none | trim | upper | lower | default
	DefaultValue string `json:"defaultValue"` // kind=default 时使用
}

// TableMapping 将 Excel 列映射到某张表，支持一个 sheet 对应多表
type TableMapping struct {
	TableName       string                     `json:"tableName"`
	Mode            string                     `json:"mode"` // create | update | upsert
	KeyColumns      []string                   `json:"keyColumns"`
	ColumnMap       map[string]string          `json:"columnMap"`       // Excel 表头 -> 数据库列名
	Transforms      map[string]ColumnTransform `json:"transforms"`      // Excel 表头 -> 转换配置（可选）
	AutoCreateTable bool                       `json:"autoCreateTable"` // 表不存在时自动创建
}

// SheetMapping 一个 sheet 对应多个表的配置
type SheetMapping struct {
	SheetName     string         `json:"sheetName"`
	TableMappings []TableMapping `json:"tableMappings"`
}

// ImportTemplate 导入模板
type ImportTemplate struct {
	ID          string         `json:"id,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Sheets      []SheetMapping `json:"sheets"`
}

// PreviewRequest 预览请求
type PreviewRequest struct {
	FileKey   string `json:"fileKey"`
	SheetName string `json:"sheetName"`
	MaxRows   int    `json:"maxRows"`
}

// ExecuteRequest 执行导入请求（在当前配置的 driver 下执行）
type ExecuteRequest struct {
	FileKey  string         `json:"fileKey"`
	Template ImportTemplate `json:"template"`
}
