package db

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// DataTypeNumbers 数组数字类型。
// 存储格式为逗号分隔字符串（例如 "1,2,3"）；Scan 同时兼容 JSON 数组格式（例如 "[1,2,3]"）。
type DataTypeNumbers struct {
	V []int64
}

// IsNil 判断是否是空。
func (j *DataTypeNumbers) IsNil() bool {
	return j == nil || len(j.V) == 0
}

// Value 返回逗号分隔字符串；空值返回 SQL NULL。
func (j DataTypeNumbers) Value() (driver.Value, error) {
	if len(j.V) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for i, v := range j.V {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(v, 10))
	}
	return b.String(), nil
}

// Scan 实现 sql.Scanner，支持 NULL、逗号分隔与 JSON 数组。
func (j *DataTypeNumbers) Scan(value interface{}) error {
	if j == nil {
		return fmt.Errorf("db: scan into nil *DataTypeNumbers")
	}
	if value == nil {
		j.V = nil
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("db: cannot convert %T to DataTypeNumbers", value)
	}
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		j.V = nil
		return nil
	}
	if strings.HasPrefix(s, "[") {
		var arr []int64
		if err := json.Unmarshal([]byte(s), &arr); err != nil {
			return fmt.Errorf("db: invalid DataTypeNumbers json: %w", err)
		}
		j.V = arr
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]int64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return fmt.Errorf("db: invalid DataTypeNumbers element %q: %w", part, err)
		}
		result = append(result, n)
	}
	j.V = result
	return nil
}

// MarshalJSON 输出 JSON 数组；空值输出 null。
func (j DataTypeNumbers) MarshalJSON() ([]byte, error) {
	if len(j.V) == 0 {
		return []byte("null"), nil
	}
	return json.Marshal(j.V)
}

// UnmarshalJSON 反序列化 JSON 数组。
func (j *DataTypeNumbers) UnmarshalJSON(b []byte) error {
	if j == nil {
		return fmt.Errorf("db: unmarshal into nil *DataTypeNumbers")
	}
	if len(b) == 0 || string(b) == "null" {
		j.V = nil
		return nil
	}
	values := make([]int64, 0)
	if err := json.Unmarshal(b, &values); err != nil {
		return err
	}
	j.V = values
	return nil
}

// GormDataType gorm common data type。
func (j DataTypeNumbers) GormDataType() string {
	return "string"
}
