package uploadstore

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"excel-to-postgres-import/internal/excel"
)

// Driver 抽象上传 Excel 后的 Workbook 存储
// 可以是内存、本地文件、S3 等
type Driver interface {
	Save(ctx context.Context, key string, wb *excel.Workbook) error
	Load(ctx context.Context, key string) (*excel.Workbook, error)
	Delete(ctx context.Context, key string) error
}

type Factory func() (Driver, error)

var (
	registry   = make(map[string]Factory)
	registryMu sync.RWMutex
)

// Register 注册上传存储驱动，name 如 "mem"、"local"、"s3"
func Register(name string, f Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		panic("uploadstore: empty driver name")
	}
	registry[name] = f
}

// Store 当前使用的上传存储
type Store struct {
	Name   string
	Driver Driver
}

// NewStore 根据环境变量 UPLOAD_STORE 选择具体 driver
// 默认为 "mem"
func NewStore() (*Store, error) {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("UPLOAD_STORE")))
	if name == "" {
		name = "mem"
	}
	registryMu.RLock()
	f := registry[name]
	registryMu.RUnlock()
	if f == nil {
		return nil, fmt.Errorf("uploadstore: unknown driver %q (registered: %v)", name, registeredNames())
	}
	drv, err := f()
	if err != nil {
		return nil, err
	}
	return &Store{Name: name, Driver: drv}, nil
}

func registeredNames() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	return out
}

