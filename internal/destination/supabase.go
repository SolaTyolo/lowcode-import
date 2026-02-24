package destination

import (
	"errors"
	"os"

	"excel-to-postgres-import/internal/supabase"
)

var (
	errSupabaseURLRequired = errors.New("supabase driver requires SUPABASE_URL")
	errSupabaseKeyRequired = errors.New("supabase driver requires SUPABASE_SERVICE_ROLE_KEY or SUPABASE_ANON_KEY")
)

func init() {
	Register("supabase", NewSupabaseDriver)
}

// NewSupabaseDriver 从环境变量创建 Supabase REST 驱动
// 使用 SUPABASE_URL + SUPABASE_SERVICE_ROLE_KEY（或 SUPABASE_ANON_KEY）
func NewSupabaseDriver() (Driver, error) {
	baseURL := os.Getenv("SUPABASE_URL")
	if baseURL == "" {
		return nil, errSupabaseURLRequired
	}
	apiKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("SUPABASE_ANON_KEY")
	}
	if apiKey == "" {
		return nil, errSupabaseKeyRequired
	}
	client := supabase.NewClient(baseURL, apiKey)
	if client == nil {
		return nil, errSupabaseKeyRequired
	}
	return client, nil
}
