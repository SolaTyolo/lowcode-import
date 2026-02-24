package excel

import (
	"bytes"
	"io"

	"github.com/xuri/excelize/v2"
)

// SheetData 单个 sheet 的解析结果（JSON 使用小写字段名）
type SheetData struct {
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

// Workbook 整个 Excel 的解析结果
type Workbook struct {
	SheetNames []string             `json:"sheetNames"`
	Sheets     map[string]SheetData `json:"sheets"`
}

// Parse 从 reader 解析 Excel，返回所有 sheet 名称及每个 sheet 的表头+行数据
func Parse(r io.Reader) (*Workbook, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	names := f.GetSheetList()
	sheets := make(map[string]SheetData)
	for _, name := range names {
		rows, err := f.GetRows(name)
		if err != nil {
			return nil, err
		}
		var headers []string
		var dataRows [][]string
		for i, row := range rows {
			// 补齐列数到与第一行一致
			line := make([]string, 0, len(row))
			for _, cell := range row {
				line = append(line, cell)
			}
			if i == 0 {
				headers = line
			} else {
				// 保证每行长度与 headers 一致
				for len(line) < len(headers) {
					line = append(line, "")
				}
				dataRows = append(dataRows, line[:len(headers)])
			}
		}
		sheets[name] = SheetData{Headers: headers, Rows: dataRows}
	}
	return &Workbook{SheetNames: names, Sheets: sheets}, nil
}

// Preview 返回某 sheet 的预览（前 maxRows 行）
func (w *Workbook) Preview(sheetName string, maxRows int) *SheetData {
	if maxRows <= 0 {
		maxRows = 20
	}
	s, ok := w.Sheets[sheetName]
	if !ok {
		return nil
	}
	if len(s.Rows) <= maxRows {
		return &s
	}
	return &SheetData{
		Headers: s.Headers,
		Rows:    s.Rows[:maxRows],
	}
}
