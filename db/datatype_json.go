package db

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// DataTypeJson 以文本形式存储的 JSON 数据。
type DataTypeJson struct {
	json.RawMessage
}

// IsEmpty 判断是否是空。
func (j *DataTypeJson) IsEmpty() bool {
	return j == nil || len(j.RawMessage) == 0
}

// Value 返回 JSON 文本；空值返回 SQL NULL。
func (j DataTypeJson) Value() (driver.Value, error) {
	if j.IsEmpty() {
		return nil, nil
	}
	if !json.Valid(j.RawMessage) {
		return nil, fmt.Errorf("db: invalid json value")
	}
	return string(j.RawMessage), nil
}

// Scan 实现 sql.Scanner。
func (j *DataTypeJson) Scan(value interface{}) error {
	if j == nil {
		return fmt.Errorf("db: scan into nil *DataTypeJson")
	}
	if value == nil {
		j.RawMessage = nil
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("db: cannot convert %T to DataTypeJson", value)
	}
	if len(data) == 0 {
		j.RawMessage = nil
		return nil
	}
	if !json.Valid(data) {
		return fmt.Errorf("db: invalid json value")
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	j.RawMessage = cp
	return nil
}

// MarshalJSON 原样输出 JSON；空值输出 null。
func (j DataTypeJson) MarshalJSON() ([]byte, error) {
	if j.IsEmpty() {
		return []byte("null"), nil
	}
	if !json.Valid(j.RawMessage) {
		return nil, fmt.Errorf("db: invalid json value")
	}
	cp := make([]byte, len(j.RawMessage))
	copy(cp, j.RawMessage)
	return cp, nil
}

// UnmarshalJSON 反序列化 JSON；null 置空。
func (j *DataTypeJson) UnmarshalJSON(b []byte) error {
	if j == nil {
		return fmt.Errorf("db: unmarshal into nil *DataTypeJson")
	}
	if len(b) == 0 || string(b) == "null" {
		j.RawMessage = nil
		return nil
	}
	if !json.Valid(b) {
		return fmt.Errorf("db: invalid json value")
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	j.RawMessage = cp
	return nil
}

func (j DataTypeJson) String() string {
	return string(j.RawMessage)
}

// GormDataType gorm common data type。
func (j DataTypeJson) GormDataType() string {
	return "string"
}

// UnmarshalTo 将 JSON 转换为其他类型。
func (j *DataTypeJson) UnmarshalTo(v interface{}) error {
	if j.IsEmpty() {
		return fmt.Errorf("db: empty json value")
	}
	return json.Unmarshal(j.RawMessage, v)
}
