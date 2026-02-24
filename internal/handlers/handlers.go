package handlers

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"excel-to-postgres-import/internal/destination"
	"excel-to-postgres-import/internal/excel"
	"excel-to-postgres-import/internal/importengine"
	"excel-to-postgres-import/internal/models"
	"excel-to-postgres-import/internal/uploadstore"
)

type Handlers struct {
	Store         *destination.Store   // 当前 destination store（持有 Driver）
	UploadStore   *uploadstore.Store   // 上传文件使用的存储（mem/local/s3）
	Engine        *importengine.Engine
	uploadDir     string
	templatesPath string
}

func New(store *destination.Store, uploadStore *uploadstore.Store, uploadDir, templatesPath string) *Handlers {
	if uploadDir == "" {
		uploadDir = filepath.Join(os.TempDir(), "excel-import")
	}
	_ = os.MkdirAll(uploadDir, 0755)
	if templatesPath == "" {
		templatesPath = filepath.Join(uploadDir, "templates.json")
	}
	return &Handlers{
		Store:         store,
		UploadStore:   uploadStore,
		Engine:        importengine.New(),
		uploadDir:     uploadDir,
		templatesPath: templatesPath,
	}
}

// GetConfig 返回当前 destination 驱动类型
func (h *Handlers) GetConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"driver": h.Store.DriverName})
}

// Upload 接收 Excel 文件，解析后缓存，返回 fileKey 和 sheet 列表
func (h *Handlers) Upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "upload error: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	wb, err := excel.Parse(file)
	if err != nil {
		http.Error(w, "parse excel: "+err.Error(), http.StatusBadRequest)
		return
	}
	fileKey := time.Now().Format("20060102150405") + "-" + randomID(8)
	if err := h.UploadStore.Driver.Save(r.Context(), fileKey, wb); err != nil {
		http.Error(w, "store workbook: "+err.Error(), http.StatusInternalServerError)
		return
	}

	type sheetInfo struct {
		Headers  []string `json:"headers"`
		RowCount int      `json:"rowCount"`
	}
	sheetsInfo := make(map[string]sheetInfo)
	for name, data := range wb.Sheets {
		sheetsInfo[name] = sheetInfo{Headers: data.Headers, RowCount: len(data.Rows)}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"fileKey":    fileKey,
		"sheetNames": wb.SheetNames,
		"sheets":     sheetsInfo,
	})
}

// ListTables 从当前 driver（Postgres 或 Supabase REST）拉取表列表
func (h *Handlers) ListTables(w http.ResponseWriter, r *http.Request) {
	tables, err := h.Store.Driver.ListTables(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tables)
}

// ListColumns 从当前 driver 拉取指定表的列信息
func (h *Handlers) ListColumns(w http.ResponseWriter, r *http.Request) {
	schema := r.URL.Query().Get("schema")
	table := r.URL.Query().Get("table")
	if schema == "" || table == "" {
		http.Error(w, "schema and table required", http.StatusBadRequest)
		return
	}
	cols, err := h.Store.Driver.ListColumns(r.Context(), schema, table)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(cols)
}

// Execute 在当前 driver 下执行导入（create/insert/upsert）
func (h *Handlers) Execute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req models.ExecuteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if req.FileKey == "" {
		http.Error(w, "fileKey required", http.StatusBadRequest)
		return
	}

	wb, err := h.UploadStore.Driver.Load(r.Context(), req.FileKey)
	if err != nil || wb == nil {
		http.Error(w, "file not found or expired", http.StatusNotFound)
		return
	}

	created, updated, err := h.Engine.Run(r.Context(), h.Store.Driver, wb, req.Template)
	if err != nil {
		http.Error(w, "import failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"created": created,
		"updated": updated,
	})
}

// ListTemplates 返回已保存的导入模板列表
func (h *Handlers) ListTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadTemplates()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

// GetTemplate 获取单个模板
func (h *Handlers) GetTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	list, err := h.loadTemplates()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for _, t := range list {
		if t.ID == id {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(t)
			return
		}
	}
	http.Error(w, "template not found", http.StatusNotFound)
}

// SaveTemplate 保存导入模板
func (h *Handlers) SaveTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var t models.ImportTemplate
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if t.Name == "" {
		http.Error(w, "name required", http.StatusBadRequest)
		return
	}
	list, _ := h.loadTemplates()
	if list == nil {
		list = []models.ImportTemplate{}
	}
	if t.ID == "" {
		t.ID = randomID(12)
		list = append(list, t)
	} else {
		for i := range list {
			if list[i].ID == t.ID {
				list[i] = t
				break
			}
		}
	}
	if err := h.saveTemplates(list); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(t)
}

func (h *Handlers) loadTemplates() ([]models.ImportTemplate, error) {
	data, err := os.ReadFile(h.templatesPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []models.ImportTemplate{}, nil
		}
		return nil, err
	}
	var list []models.ImportTemplate
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (h *Handlers) saveTemplates(list []models.ImportTemplate) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(h.templatesPath, data, 0644)
}

func randomID(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b)
}
