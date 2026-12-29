package db

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// DataTypeDateStamp 时间戳类型（DATETIME/TIMESTAMP），JSON 输出格式为 YYYY-MM-DD HH:MM:SS。
type DataTypeDateStamp struct {
	*time.Time
}

// IsNil 判断是否是空。
func (j *DataTypeDateStamp) IsNil() bool {
	return j == nil || j.Time == nil
}

func (j DataTypeDateStamp) Value() (driver.Value, error) {
	if j.Time == nil {
		return nil, nil
	}
	return *j.Time, nil
}

// Scan 实现 sql.Scanner。
func (j *DataTypeDateStamp) Scan(v interface{}) error {
	if j == nil {
		return fmt.Errorf("db: scan into nil *DataTypeDateStamp")
	}
	t, err := timeFromScanValue(v, "2006-01-02 15:04:05", time.RFC3339)
	if err != nil {
		return err
	}
	j.Time = t
	return nil
}

// MarshalJSON 输出 YYYY-MM-DD HH:MM:SS；nil 或零值输出 null。
func (j DataTypeDateStamp) MarshalJSON() ([]byte, error) {
	if j.Time == nil || j.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(j.Time.Format("2006-01-02 15:04:05"))
}

// UnmarshalJSON 支持日期时间、日期与 RFC3339，null/空串置空。
func (j *DataTypeDateStamp) UnmarshalJSON(b []byte) error {
	if j == nil {
		return fmt.Errorf("db: unmarshal into nil *DataTypeDateStamp")
	}
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` {
		j.Time = nil
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return fmt.Errorf("db: DataTypeDateStamp expects JSON string: %w", err)
	}
	if strings.TrimSpace(str) == "" {
		j.Time = nil
		return nil
	}
	t, err := parseFlexibleTime(str, "2006-01-02 15:04:05", time.RFC3339)
	if err != nil {
		return err
	}
	j.Time = &t
	return nil
}

// GormDataType gorm common data type。
func (j DataTypeDateStamp) GormDataType() string {
	return "timestamp"
}
