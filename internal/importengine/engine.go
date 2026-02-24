package importengine

import (
	"context"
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

// Run 根据模板将 Excel 数据导入到当前 destination Driver
func (e *Engine) Run(ctx context.Context, drv destination.Driver, wb *excel.Workbook, template models.ImportTemplate) (created, updated int, err error) {
	for _, sm := range template.Sheets {
		sheet, ok := wb.Sheets[sm.SheetName]
		if !ok {
			continue
		}
		for _, tm := range sm.TableMappings {
			c, u, err := e.runTable(ctx, drv, &sheet, &tm)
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

func (e *Engine) runTable(ctx context.Context, drv destination.Driver, sheet *excel.SheetData, tm *models.TableMapping) (created, updated int, err error) {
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
		return e.runCreate(ctx, drv, schema, tbl, dbCols, sheet, tm.ColumnMap, excelColIndex, getVal)
	case "update":
		return e.runUpdate(ctx, drv, schema, tbl, dbCols, tm.KeyColumns, sheet, tm.ColumnMap, excelColIndex, getVal)
	case "upsert":
		return e.runUpsert(ctx, drv, schema, tbl, dbCols, tm.KeyColumns, sheet, tm.ColumnMap, excelColIndex, getVal)
	default:
		return e.runCreate(ctx, drv, schema, tbl, dbCols, sheet, tm.ColumnMap, excelColIndex, getVal)
	}
}

type getValFunc func(row []string, excelH string) string

func (e *Engine) runCreate(ctx context.Context, drv destination.Driver, schema, table string, dbCols []string, sheet *excel.SheetData, columnMap map[string]string, excelColIndex map[string]int, getVal getValFunc) (created, _ int, err error) {
	for _, row := range sheet.Rows {
		rowArgs := make([]interface{}, len(dbCols))
		for excelH, dbCol := range columnMap {
			for i, c := range dbCols {
				if c == dbCol {
					rowArgs[i] = getVal(row, excelH)
					break
				}
			}
		}
		if err := drv.ExecInsert(ctx, schema, table, dbCols, rowArgs); err != nil {
			return created, 0, err
		}
		created++
	}
	return created, 0, nil
}

func (e *Engine) runUpdate(ctx context.Context, drv destination.Driver, schema, table string, dbCols []string, keyCols []string, sheet *excel.SheetData, columnMap map[string]string, excelColIndex map[string]int, getVal getValFunc) (_, updated int, err error) {
	for _, row := range sheet.Rows {
		rowArgs := make([]interface{}, len(dbCols))
		for excelH, dbCol := range columnMap {
			for i, c := range dbCols {
				if c == dbCol {
					rowArgs[i] = getVal(row, excelH)
					break
				}
			}
		}
		n, err := drv.ExecUpdate(ctx, schema, table, dbCols, keyCols, rowArgs)
		if err != nil {
			return 0, updated, err
		}
		updated += n
	}
	return 0, updated, nil
}

func (e *Engine) runUpsert(ctx context.Context, drv destination.Driver, schema, table string, dbCols []string, keyCols []string, sheet *excel.SheetData, columnMap map[string]string, excelColIndex map[string]int, getVal getValFunc) (created, updated int, err error) {
	for _, row := range sheet.Rows {
		rowArgs := make([]interface{}, len(dbCols))
		for excelH, dbCol := range columnMap {
			for i, c := range dbCols {
				if c == dbCol {
					rowArgs[i] = getVal(row, excelH)
					break
				}
			}
		}
		createdOne, err := drv.ExecUpsert(ctx, schema, table, dbCols, keyCols, rowArgs)
		if err != nil {
			return created, updated, err
		}
		if createdOne {
			created++
		} else {
			updated++
		}
	}
	return created, updated, nil
}
