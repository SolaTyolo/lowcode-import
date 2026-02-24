package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"excel-to-postgres-import/internal/destination" // 含 postgres、supabase 等 store drivers 的 init 注册
	"excel-to-postgres-import/internal/handlers"
	"excel-to-postgres-import/internal/uploadstore"
)

func main() {
	store, err := destination.NewStore()
	if err != nil {
		log.Fatalf("destination store: %v", err)
	}
	// Postgres 驱动需在进程退出时关闭连接
	if c, ok := store.Driver.(interface{ Close() }); ok {
		defer c.Close()
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = filepath.Join(os.TempDir(), "excel-import")
	}
	_ = os.MkdirAll(uploadDir, 0755)
	templatesPath := os.Getenv("TEMPLATES_PATH")
	if templatesPath == "" {
		templatesPath = filepath.Join(uploadDir, "templates.json")
	}

	uploadStore, err := uploadstore.NewStore()
	if err != nil {
		log.Fatalf("upload store: %v", err)
	}

	h := handlers.New(store, uploadStore, uploadDir, templatesPath)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/config", h.GetConfig)
	mux.HandleFunc("/api/upload", h.Upload)
	mux.HandleFunc("/api/tables", h.ListTables)
	mux.HandleFunc("/api/columns", h.ListColumns)
	mux.HandleFunc("/api/import/execute", h.Execute)
	mux.HandleFunc("/api/templates", h.ListTemplates)
	mux.HandleFunc("/api/templates/get", h.GetTemplate)
	mux.HandleFunc("/api/templates/save", h.SaveTemplate)

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "static"
	}
	mux.Handle("/", http.FileServer(http.Dir(staticDir)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}
	log.Printf("destination driver=%s listening on http://localhost:%s", store.DriverName, port)
	if err := http.ListenAndServe(":"+port, cors(mux)); err != nil {
		log.Fatal(err)
	}
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
