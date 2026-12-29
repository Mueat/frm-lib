package db

import (
	"fmt"
	"time"
)

// commonTimeLayouts 用于兼容数据库驱动可能返回的常见时间字符串格式。
var commonTimeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

// parseFlexibleTime 先按优先布局解析，再尝试常见布局。
func parseFlexibleTime(s string, preferred ...string) (time.Time, error) {
	for _, layout := range preferred {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	for _, layout := range commonTimeLayouts {
		if layout == time.RFC3339 || layout == time.RFC3339Nano {
			if t, err := time.Parse(layout, s); err == nil {
				return t, nil
			}
			continue
		}
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("db: cannot parse time %q", s)
}

func timeFromScanValue(v interface{}, preferred ...string) (*time.Time, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		cp := t
		return &cp, nil
	case *time.Time:
		if t == nil {
			return nil, nil
		}
		cp := *t
		return &cp, nil
	case []byte:
		if len(t) == 0 {
			return nil, nil
		}
		parsed, err := parseFlexibleTime(string(t), preferred...)
		if err != nil {
			return nil, err
		}
		return &parsed, nil
	case string:
		if t == "" {
			return nil, nil
		}
		parsed, err := parseFlexibleTime(t, preferred...)
		if err != nil {
			return nil, err
		}
		return &parsed, nil
	default:
		return nil, fmt.Errorf("db: cannot convert %T to time", v)
	}
}
