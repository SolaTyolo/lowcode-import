package uploadstore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"excel-to-postgres-import/internal/excel"
)

// 本地文件实现：将 Workbook 以 JSON 形式存到磁盘
// 根目录由环境变量 UPLOAD_STORE_DIR 控制，未设置时使用系统临时目录
type localDriver struct {
	root string
}

func NewLocalDriver() (Driver, error) {
	root := os.Getenv("UPLOAD_STORE_DIR")
	if root == "" {
		root = filepath.Join(os.TempDir(), "excel-import-store")
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, err
	}
	return &localDriver{root: root}, nil
}

func init() {
	Register("local", NewLocalDriver)
}

func (d *localDriver) pathFor(key string) (string, error) {
	if key == "" {
		return "", errors.New("uploadstore/local: empty key")
	}
	return filepath.Join(d.root, key+".json"), nil
}

func (d *localDriver) Save(_ context.Context, key string, wb *excel.Workbook) error {
	p, err := d.pathFor(key)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(wb, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0644)
}

func (d *localDriver) Load(ctx context.Context, key string) (*excel.Workbook, error) {
	p, err := d.pathFor(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var wb excel.Workbook
	if err := json.Unmarshal(data, &wb); err != nil {
		return nil, err
	}
	return &wb, nil
}

func (d *localDriver) Delete(_ context.Context, key string) error {
	p, err := d.pathFor(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

