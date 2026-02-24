// Package destination 提供目标存储的抽象与注册机制。
// db（Postgres）和 supabase（REST）均为 Store 的 driver 实现；
// 扩展其他目标（如 MySQL、BigQuery）时，实现 Driver 接口并在 init 中 Register 即可。
package destination

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// Factory 驱动工厂：从环境变量创建 Driver，便于扩展新目标存储
type Factory func() (Driver, error)

var (
	registry   = make(map[string]Factory)
	registryMu sync.RWMutex
)

// Register 注册一个 destination 驱动，name 如 "postgres"、"supabase"
// 扩展新目标时只需在 init 中 Register("xxx", NewXxxDriver) 即可
func Register(name string, f Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		panic("destination: empty driver name")
	}
	registry[name] = f
}

// Store 当前生效的目标存储：持有按 DRIVER 选中的 Driver 及其名称
type Store struct {
	DriverName string
	Driver     Driver
}

// NewStore 从环境变量 DRIVER 创建当前使用的 Store
// 未设置 DRIVER 时默认为 "postgres"
func NewStore() (*Store, error) {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("DRIVER")))
	if name == "" {
		name = "postgres"
	}
	registryMu.RLock()
	f := registry[name]
	registryMu.RUnlock()
	if f == nil {
		return nil, fmt.Errorf("destination: unknown driver %q (registered: %v)", name, registeredNames())
	}
	driver, err := f()
	if err != nil {
		return nil, err
	}
	return &Store{DriverName: name, Driver: driver}, nil
}

func registeredNames() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	names := make([]string, 0, len(registry))
	for k := range registry {
		names = append(names, k)
	}
	return names
}
