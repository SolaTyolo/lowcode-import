package uploadstore

import (
	"context"
	"errors"
	"sync"

	"excel-to-postgres-import/internal/excel"
)

// 内存型实现：进程内 map，适合开发 / 本地环境
type memDriver struct {
	mu   sync.RWMutex
	data map[string]*excel.Workbook
}

func NewMemDriver() (Driver, error) {
	return &memDriver{
		data: make(map[string]*excel.Workbook),
	}, nil
}

func init() {
	Register("mem", NewMemDriver)
}

func (d *memDriver) Save(_ context.Context, key string, wb *excel.Workbook) error {
	if key == "" || wb == nil {
		return errors.New("uploadstore/mem: empty key or workbook")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.data[key] = wb
	return nil
}

func (d *memDriver) Load(_ context.Context, key string) (*excel.Workbook, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	wb, ok := d.data[key]
	if !ok {
		return nil, errors.New("uploadstore/mem: not found")
	}
	return wb, nil
}

func (d *memDriver) Delete(_ context.Context, key string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.data, key)
	return nil
}

