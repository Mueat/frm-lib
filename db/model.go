package db

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Model struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type DeletedModel struct {
	Model
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty"`
}

// 分页数据结构。为兼容旧版本，上一页字段仍为 PrePage / pre_page。
type Pagination struct {
	Total       int64       `json:"total"`        // 总条数
	CurrentPage int         `json:"current_page"` // 当前页码
	PerPage     int         `json:"per_page"`     // 每页条数
	NextPage    int         `json:"next_page"`    // 下一页
	PrePage     int         `json:"pre_page"`     // 上一页
	Data        interface{} `json:"data"`         // 数据
}

const (
	// 按照日期查询
	DATEQUERY_TYPE_DATE = "date"
	// 按照季度查询
	DATEQUERY_TYPE_QUARTER = "quarter"

	// MaxPaginatePerPage 单页最多返回条数，超出会被截断为该值。
	MaxPaginatePerPage = 1000
)

// quoteColumn 校验并引用 SQL 列名，仅允许形如 column 或 table.column 的标识符。
func quoteColumn(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("db: column name is empty")
	}
	parts := strings.Split(name, ".")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || !isIdentifier(part) {
			return "", fmt.Errorf("db: invalid column name %q", name)
		}
		quoted = append(quoted, "`"+part+"`")
	}
	return strings.Join(quoted, "."), nil
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

func setQueryError(db *gorm.DB, err error) *gorm.DB {
	_ = db.AddError(err)
	if db.Error == nil {
		db.Error = err
	}
	return db
}

// QueryDate 按照日期或季度查询。
//
// query 格式使用逗号分隔：
//   - date,YYYY-MM-DD,YYYY-MM-DD：起始日期（含）到结束日期（含），任一端可留空；
//   - quarter,1,4：查询一个或多个季度（1-4，仅 MySQL）。
//
// 列名会经过标识符校验并加反引号；参数解析失败通过返回的 *gorm.DB 的 Error 报告。
func QueryDate(db *gorm.DB, fieldName string, query string) *gorm.DB {
	if db == nil {
		return nil
	}
	column, err := quoteColumn(fieldName)
	if err != nil {
		return setQueryError(db, err)
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return db
	}
	qs := strings.Split(query, ",")
	queryType := strings.TrimSpace(qs[0])
	switch queryType {
	case DATEQUERY_TYPE_DATE:
		if len(qs) > 1 {
			if s := strings.TrimSpace(qs[1]); s != "" {
				start, err := time.ParseInLocation("2006-01-02", s, time.Local)
				if err != nil {
					return setQueryError(db, fmt.Errorf("db: invalid start date %q: %w", s, err))
				}
				db = db.Where(column+" >= ?", start)
			}
		}
		if len(qs) > 2 {
			if s := strings.TrimSpace(qs[2]); s != "" {
				end, err := time.ParseInLocation("2006-01-02", s, time.Local)
				if err != nil {
					return setQueryError(db, fmt.Errorf("db: invalid end date %q: %w", s, err))
				}
				db = db.Where(column+" < ?", end.AddDate(0, 0, 1))
			}
		}
		return db
	case DATEQUERY_TYPE_QUARTER:
		quarters := make([]int, 0, len(qs)-1)
		for _, raw := range qs[1:] {
			s := strings.TrimSpace(raw)
			if s == "" {
				continue
			}
			q, err := strconv.Atoi(s)
			if err != nil || q < 1 || q > 4 {
				return setQueryError(db, fmt.Errorf("db: invalid quarter %q, expected 1-4", raw))
			}
			quarters = append(quarters, q)
		}
		if len(quarters) == 0 {
			return db
		}
		return db.Where("QUARTER("+column+") IN ?", quarters)
	default:
		return setQueryError(db, fmt.Errorf("db: unsupported date query type %q", queryType))
	}
}

// Paginate 获取分页数据。
// args 第一个参数为当前页码（默认 1），第二个参数为每页条数（默认 20，最大 MaxPaginatePerPage）。
// 注意：调用方应传入尚未附加 Offset/Limit 的查询；当页码超出范围时不会执行 Find，data 保持原值。
func Paginate(db *gorm.DB, data interface{}, args ...int) (*Pagination, error) {
	if db == nil {
		return nil, errors.New("db: Paginate called with nil *gorm.DB")
	}
	page := 1
	perPage := 20
	if len(args) > 0 && args[0] > 0 {
		page = args[0]
	}
	if len(args) > 1 && args[1] > 0 {
		perPage = args[1]
	}
	if perPage > MaxPaginatePerPage {
		perPage = MaxPaginatePerPage
	}

	var count int64
	if err := db.Session(&gorm.Session{}).Count(&count).Error; err != nil {
		return nil, err
	}
	offset := (page - 1) * perPage
	if count > 0 && int64(offset) < count {
		if err := db.Session(&gorm.Session{}).Offset(offset).Limit(perPage).Find(data).Error; err != nil {
			return nil, err
		}
	}

	nextPage := 0
	if count > int64(page)*int64(perPage) {
		nextPage = page + 1
	}
	prePage := 0
	if page > 1 {
		prePage = page - 1
	}

	return &Pagination{
		Total:       count,
		CurrentPage: page,
		PerPage:     perPage,
		NextPage:    nextPage,
		PrePage:     prePage,
		Data:        data,
	}, nil
}
