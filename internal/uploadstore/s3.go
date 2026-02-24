package uploadstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"excel-to-postgres-import/internal/excel"
)

// 为了避免在示例中引入较重的 AWS 依赖，这里的 S3 driver
// 仅保留接口与结构，具体实现可按需要补充。

type s3Driver struct{}

func NewS3Driver() (Driver, error) {
	// 这里可以检查必须的环境变量，如 S3_BUCKET 等
	if os.Getenv("S3_BUCKET") == "" {
		return nil, errors.New("uploadstore/s3: S3_BUCKET not set")
	}
	return &s3Driver{}, nil
}

func init() {
	Register("s3", NewS3Driver)
}

func (d *s3Driver) Save(_ context.Context, key string, wb *excel.Workbook) error {
	// 占位实现：序列化为 JSON，并提示未真正上传
	_, err := json.Marshal(wb)
	if err != nil {
		return err
	}
	return fmt.Errorf("uploadstore/s3: Save not implemented, key=%s", key)
}

func (d *s3Driver) Load(_ context.Context, key string) (*excel.Workbook, error) {
	return nil, fmt.Errorf("uploadstore/s3: Load not implemented, key=%s", key)
}

func (d *s3Driver) Delete(_ context.Context, key string) error {
	return fmt.Errorf("uploadstore/s3: Delete not implemented, key=%s", key)
}

