package models

// ColumnTransform 单列转换配置（Hevo-style）
type ColumnTransform struct {
	Kind         string `json:"kind"`         // none | trim | upper | lower | default
	DefaultValue string `json:"defaultValue"` // kind=default 时使用
}

// ReferenceMapping 描述子表某列如何引用父表返回的字段（例如订单明细引用订单的自增 id）
// 约定：父表使用自身的 KeyColumns 作为业务键，子表必须也能从 Excel 列映射出同样的业务键。
type ReferenceMapping struct {
	// TargetColumn 子表中要写入的列名（通常是外键列，例如 order_id）
	TargetColumn string `json:"targetColumn"`
	// FromTable 父表的完整表名，应与某个 TableMapping.TableName 一致，例如 "public.orders"
	FromTable string `json:"fromTable"`
	// ParentReturnedField 父表返回结果中要引用的字段名，例如 "id"
	ParentReturnedField string `json:"parentReturnedField"`
}

// TableMapping 将 Excel 列映射到某张表，支持一个 sheet 对应多表
type TableMapping struct {
	TableName       string                      `json:"tableName"`
	Mode            string                      `json:"mode"` // create | update | upsert
	KeyColumns      []string                    `json:"keyColumns"`
	ColumnMap       map[string]string           `json:"columnMap"`       // Excel 表头 -> 数据库列名
	Transforms      map[string]ColumnTransform  `json:"transforms"`      // Excel 表头 -> 转换配置（可选）
	AutoCreateTable bool                        `json:"autoCreateTable"` // 表不存在时自动创建
	References      []ReferenceMapping          `json:"references"`      // 子表外键引用父表返回字段的配置（可选）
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
