package db

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// DataTypeDate 日期类型（DATE），JSON 输出格式为 YYYY-MM-DD。
type DataTypeDate struct {
	*time.Time
}

// IsNil 判断是否是空。
func (j *DataTypeDate) IsNil() bool {
	return j == nil || j.Time == nil
}

func (j DataTypeDate) Value() (driver.Value, error) {
	if j.Time == nil {
		return nil, nil
	}
	return *j.Time, nil
}

// Scan 实现 sql.Scanner。
func (j *DataTypeDate) Scan(v interface{}) error {
	if j == nil {
		return fmt.Errorf("db: scan into nil *DataTypeDate")
	}
	t, err := timeFromScanValue(v, "2006-01-02", "2006-01-02 15:04:05")
	if err != nil {
		return err
	}
	j.Time = t
	return nil
}

// MarshalJSON 输出 YYYY-MM-DD；nil 或零值输出 null。
func (j DataTypeDate) MarshalJSON() ([]byte, error) {
	if j.Time == nil || j.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(j.Time.Format("2006-01-02"))
}

// UnmarshalJSON 支持 "YYYY-MM-DD"、日期时间与 RFC3339，null/空串置空。
func (j *DataTypeDate) UnmarshalJSON(b []byte) error {
	if j == nil {
		return fmt.Errorf("db: unmarshal into nil *DataTypeDate")
	}
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` {
		j.Time = nil
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return fmt.Errorf("db: DataTypeDate expects JSON string: %w", err)
	}
	if strings.TrimSpace(str) == "" {
		j.Time = nil
		return nil
	}
	t, err := parseFlexibleTime(str, "2006-01-02", "2006-01-02 15:04:05")
	if err != nil {
		return err
	}
	j.Time = &t
	return nil
}

// GormDataType gorm common data type。
func (j DataTypeDate) GormDataType() string {
	return "date"
}
