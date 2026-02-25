package importengine

import (
	"context"
	"fmt"
	"strings"

	"excel-to-postgres-import/internal/db"
	"excel-to-postgres-import/internal/destination"
	"excel-to-postgres-import/internal/excel"
	"excel-to-postgres-import/internal/models"
)

type Engine struct{}

func New() *Engine {
	return &Engine{}
}

// relKey 用于在导入过程中缓存父表记录的业务键
type relKey struct {
	Table string
	Key   string
}

// Run 根据模板将 Excel 数据导入到当前 destination Driver
func (e *Engine) Run(ctx context.Context, drv destination.Driver, wb *excel.Workbook, template models.ImportTemplate) (created, updated int, err error) {
	// 预扫描模板，收集每个表的主键列与需要从父表返回的列
	parentKeyCols := make(map[string][]string)           // tableName -> keyColumns（DB 列）
	parentReturnCols := make(map[string][]string)        // tableName -> 需要返回的列名（例如 id）
	returnColsSet := make(map[string]map[string]struct{}) // 内部去重集合

	for _, sm := range template.Sheets {
		for _, tm := range sm.TableMappings {
			if len(tm.KeyColumns) > 0 && parentKeyCols[tm.TableName] == nil {
				// 拷贝一份，避免后续被修改
				keys := make([]string, len(tm.KeyColumns))
				copy(keys, tm.KeyColumns)
				parentKeyCols[tm.TableName] = keys
			}
		}
	}
	for _, sm := range template.Sheets {
		for _, tm := range sm.TableMappings {
			for _, ref := range tm.References {
				if ref.FromTable == "" || ref.ParentReturnedField == "" {
					continue
				}
				if returnColsSet[ref.FromTable] == nil {
					returnColsSet[ref.FromTable] = make(map[string]struct{})
				}
				returnColsSet[ref.FromTable][ref.ParentReturnedField] = struct{}{}
			}
		}
	}
	for tbl, set := range returnColsSet {
		var cols []string
		for c := range set {
			cols = append(cols, c)
		}
		parentReturnCols[tbl] = cols
	}

	relCache := make(map[relKey]map[string]interface{})

	for _, sm := range template.Sheets {
		sheet, ok := wb.Sheets[sm.SheetName]
		if !ok {
			continue
		}
		for _, tm := range sm.TableMappings {
			c, u, err := e.runTable(ctx, drv, &sheet, &tm, parentKeyCols, parentReturnCols, relCache)
			if err != nil {
				return created, updated, err
			}
			created += c
			updated += u
		}
	}
	return created, updated, nil
}

func applyTransform(raw string, t *models.ColumnTransform) string {
	if t == nil || t.Kind == "" || t.Kind == "none" {
		return raw
	}
	switch t.Kind {
	case "trim":
		return strings.TrimSpace(raw)
	case "upper":
		return strings.ToUpper(raw)
	case "lower":
		return strings.ToLower(raw)
	case "default":
		if strings.TrimSpace(raw) == "" {
			return t.DefaultValue
		}
		return raw
	}
	return raw
}

// buildBusinessKey 根据 DB 的 keyColumns 与当前行参数构建业务键，用于在 relCache 中索引父表记录
func buildBusinessKey(keyCols []string, dbCols []string, rowArgs []interface{}) string {
	if len(keyCols) == 0 {
		return ""
	}
	index := make(map[string]int, len(dbCols))
	for i, c := range dbCols {
		index[c] = i
	}
	var b strings.Builder
	for i, k := range keyCols {
		if i > 0 {
			b.WriteString("|")
		}
		if idx, ok := index[k]; ok && idx < len(rowArgs) {
			if v, ok2 := rowArgs[idx].(string); ok2 {
				b.WriteString(v)
			} else {
				b.WriteString(strings.TrimSpace(fmt.Sprint(rowArgs[idx])))
			}
		}
	}
	return b.String()
}

// applyReferencesForRow 根据 TableMapping.References，使用父表缓存填充当前行的外键列
func applyReferencesForRow(tm *models.TableMapping, row []string, dbCols []string, rowArgs []interface{}, getVal getValFunc, relCache map[relKey]map[string]interface{}, parentKeyCols map[string][]string) {
	if len(tm.References) == 0 {
		return
	}
	// 将当前表的 ColumnMap 反转：DB 列 -> Excel 列
	dbToExcel := make(map[string]string, len(tm.ColumnMap))
	for excelH, dbCol := range tm.ColumnMap {
		dbToExcel[dbCol] = excelH
	}

	for _, ref := range tm.References {
		parentKeys := parentKeyCols[ref.FromTable]
		if len(parentKeys) == 0 {
			continue
		}
		// 按父表的 keyColumns 从当前行 Excel 中构造业务键
		var b strings.Builder
		for i, k := range parentKeys {
			if i > 0 {
				b.WriteString("|")
			}
			excelH, ok := dbToExcel[k]
			if !ok {
				// 当前表没有对应的业务键列，无法关联
				continue
			}
			b.WriteString(getVal(row, excelH))
		}
		key := b.String()
		if key == "" {
			continue
		}
		rk := relKey{Table: ref.FromTable, Key: key}
		parentRow, ok := relCache[rk]
		if !ok || parentRow == nil {
			continue
		}
		val, ok := parentRow[ref.ParentReturnedField]
		if !ok {
			continue
		}
		// 将父表返回的字段值写入当前行指定列
		for i, c := range dbCols {
			if c == ref.TargetColumn && i < len(rowArgs) {
				rowArgs[i] = val
				break
			}
		}
	}
}

func (e *Engine) runTable(ctx context.Context, drv destination.Driver, sheet *excel.SheetData, tm *models.TableMapping, parentKeyCols map[string][]string, parentReturnCols map[string][]string, relCache map[relKey]map[string]interface{}) (created, updated int, err error) {
	if len(sheet.Headers) == 0 || len(tm.ColumnMap) == 0 {
		return 0, 0, nil
	}
	table := tm.TableName
	if !strings.Contains(table, ".") {
		table = "public." + table
	}
	parts := strings.SplitN(table, ".", 2)
	schema, tbl := "public", table
	if len(parts) == 2 {
		schema, tbl = parts[0], parts[1]
	}

	var dbCols []string
	excelColIndex := make(map[string]int)
	for i, h := range sheet.Headers {
		excelColIndex[h] = i
	}
	for excelH, dbCol := range tm.ColumnMap {
		if _, ok := excelColIndex[excelH]; ok {
			dbCols = append(dbCols, dbCol)
		}
	}
	if len(dbCols) == 0 {
		return 0, 0, nil
	}

	if tm.AutoCreateTable {
		colDefs := make([]db.ColumnDef, 0, len(dbCols))
		for _, c := range dbCols {
			colDefs = append(colDefs, db.ColumnDef{Name: c, Type: "text"})
		}
		if err := drv.CreateTableIfNotExists(ctx, schema, tbl, colDefs); err != nil {
			return 0, 0, err
		}
	}

	getVal := func(row []string, excelH string) string {
		idx, ok := excelColIndex[excelH]
		raw := ""
		if ok && idx < len(row) {
			raw = row[idx]
		}
		if tm.Transforms != nil {
			if tr, has := tm.Transforms[excelH]; has {
				return applyTransform(raw, &tr)
			}
		}
		return strings.TrimSpace(raw)
	}

	switch tm.Mode {
	case "create":
		return e.runCreate(ctx, drv, schema, tbl, dbCols, tm.KeyColumns, sheet, tm.ColumnMap, excelColIndex, getVal, tm, parentKeyCols, parentReturnCols, relCache)
	case "update":
		return e.runUpdate(ctx, drv, schema, tbl, dbCols, tm.KeyColumns, sheet, tm.ColumnMap, excelColIndex, getVal, tm, parentKeyCols, parentReturnCols, relCache)
	case "upsert":
		return e.runUpsert(ctx, drv, schema, tbl, dbCols, tm.KeyColumns, sheet, tm.ColumnMap, excelColIndex, getVal, tm, parentKeyCols, parentReturnCols, relCache)
	default:
		return e.runCreate(ctx, drv, schema, tbl, dbCols, tm.KeyColumns, sheet, tm.ColumnMap, excelColIndex, getVal, tm, parentKeyCols, parentReturnCols, relCache)
	}
}

type getValFunc func(row []string, excelH string) string

func buildKeyExcelHeaders(keyCols []string, columnMap map[string]string) []string {
	if len(keyCols) == 0 {
		return nil
	}
	keySet := make(map[string]struct{}, len(keyCols))
	for _, k := range keyCols {
		if k == "" {
			continue
		}
		keySet[k] = struct{}{}
	}
	var keyExcel []string
	for excelH, dbCol := range columnMap {
		if _, ok := keySet[dbCol]; ok {
			keyExcel = append(keyExcel, excelH)
		}
	}
	return keyExcel
}

func makeDeduper(keyExcel []string, getVal getValFunc) func(row []string) bool {
	if len(keyExcel) == 0 {
		return func(_ []string) bool { return false }
	}
	seen := make(map[string]struct{})
	return func(row []string) bool {
		var b strings.Builder
		for i, h := range keyExcel {
			if i > 0 {
				b.WriteString("|")
			}
			b.WriteString(getVal(row, h))
		}
		k := b.String()
		if _, ok := seen[k]; ok {
			return true
		}
		seen[k] = struct{}{}
		return false
	}
}

func (e *Engine) runCreate(ctx context.Context, drv destination.Driver, schema, table string, dbCols []string, keyCols []string, sheet *excel.SheetData, columnMap map[string]string, excelColIndex map[string]int, getVal getValFunc, tm *models.TableMapping, parentKeyCols map[string][]string, parentReturnCols map[string][]string, relCache map[relKey]map[string]interface{}) (created, _ int, err error) {
	keyExcel := buildKeyExcelHeaders(keyCols, columnMap)
	shouldSkip := makeDeduper(keyExcel, getVal)
	returnCols := parentReturnCols[tm.TableName]
	for _, row := range sheet.Rows {
		if shouldSkip(row) {
			continue
		}
		rowArgs := make([]interface{}, len(dbCols))
		for excelH, dbCol := range columnMap {
			for i, c := range dbCols {
				if c == dbCol {
					rowArgs[i] = getVal(row, excelH)
					break
				}
			}
		}

		// 应用父表引用（如果当前表本身是子表）
		applyReferencesForRow(tm, row, dbCols, rowArgs, getVal, relCache, parentKeyCols)

		// 执行插入，并根据需要缓存返回字段
		ret, err := drv.ExecInsert(ctx, schema, table, dbCols, rowArgs, returnCols)
		if err != nil {
			return created, 0, err
		}
		if len(returnCols) > 0 && len(keyCols) > 0 && ret != nil {
			bkey := buildBusinessKey(keyCols, dbCols, rowArgs)
			if bkey != "" {
				relCache[relKey{Table: tm.TableName, Key: bkey}] = ret
			}
		}
		created++
	}
	return created, 0, nil
}

func (e *Engine) runUpdate(ctx context.Context, drv destination.Driver, schema, table string, dbCols []string, keyCols []string, sheet *excel.SheetData, columnMap map[string]string, excelColIndex map[string]int, getVal getValFunc, tm *models.TableMapping, parentKeyCols map[string][]string, parentReturnCols map[string][]string, relCache map[relKey]map[string]interface{}) (_, updated int, err error) {
	keyExcel := buildKeyExcelHeaders(keyCols, columnMap)
	shouldSkip := makeDeduper(keyExcel, getVal)
	for _, row := range sheet.Rows {
		if shouldSkip(row) {
			continue
		}
		rowArgs := make([]interface{}, len(dbCols))
		for excelH, dbCol := range columnMap {
			for i, c := range dbCols {
				if c == dbCol {
					rowArgs[i] = getVal(row, excelH)
					break
				}
			}
		}

		// 应用父表引用（如果当前表本身是子表）
		applyReferencesForRow(tm, row, dbCols, rowArgs, getVal, relCache, parentKeyCols)

		n, err := drv.ExecUpdate(ctx, schema, table, dbCols, keyCols, rowArgs)
		if err != nil {
			return 0, updated, err
		}
		updated += n
	}
	return 0, updated, nil
}

func (e *Engine) runUpsert(ctx context.Context, drv destination.Driver, schema, table string, dbCols []string, keyCols []string, sheet *excel.SheetData, columnMap map[string]string, excelColIndex map[string]int, getVal getValFunc, tm *models.TableMapping, parentKeyCols map[string][]string, parentReturnCols map[string][]string, relCache map[relKey]map[string]interface{}) (created, updated int, err error) {
	keyExcel := buildKeyExcelHeaders(keyCols, columnMap)
	shouldSkip := makeDeduper(keyExcel, getVal)
	returnCols := parentReturnCols[tm.TableName]
	for _, row := range sheet.Rows {
		if shouldSkip(row) {
			continue
		}
		rowArgs := make([]interface{}, len(dbCols))
		for excelH, dbCol := range columnMap {
			for i, c := range dbCols {
				if c == dbCol {
					rowArgs[i] = getVal(row, excelH)
					break
				}
			}
		}

		// 应用父表引用（如果当前表本身是子表）
		applyReferencesForRow(tm, row, dbCols, rowArgs, getVal, relCache, parentKeyCols)

		createdOne, ret, err := drv.ExecUpsert(ctx, schema, table, dbCols, keyCols, rowArgs, returnCols)
		if err != nil {
			return created, updated, err
		}
		if len(returnCols) > 0 && len(keyCols) > 0 && ret != nil {
			bkey := buildBusinessKey(keyCols, dbCols, rowArgs)
			if bkey != "" {
				// 如果是 conflict+update 路径，ret 可能为 nil，此时不更新缓存
				relCache[relKey{Table: tm.TableName, Key: bkey}] = ret
			}
		}
		if createdOne {
			created++
		} else {
			updated++
		}
	}
	return created, updated, nil
}
