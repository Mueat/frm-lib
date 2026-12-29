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

// 分页数据结构（非泛型旧版本）。为兼容旧版本，上一页字段仍为 PrePage / pre_page。
//
// Deprecated: 新代码请使用 PageResult[T] 与 PaginateG[T]，Data 为强类型切片。
type Pagination struct {
	Total       int64       `json:"total"`        // 总条数
	CurrentPage int         `json:"current_page"` // 当前页码
	PerPage     int         `json:"per_page"`     // 每页条数
	NextPage    int         `json:"next_page"`    // 下一页
	PrePage     int         `json:"pre_page"`     // 上一页
	Data        interface{} `json:"data"`         // 数据
}

// PageResult 泛型分页结果，Data 为强类型切片（空结果时是非 nil 空切片，JSON 输出 []）。
type PageResult[T any] struct {
	Total       int64 `json:"total"`        // 总条数
	CurrentPage int   `json:"current_page"` // 当前页码
	PerPage     int   `json:"per_page"`     // 每页条数
	NextPage    int   `json:"next_page"`    // 下一页
	PrePage     int   `json:"pre_page"`     // 上一页（兼容旧字段名）
	Data        []T   `json:"data"`         // 当前页数据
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

// paginateParams 解析页参数：page 默认 1，perPage 默认 20、最大 MaxPaginatePerPage。
func paginateParams(args []int) (page, perPage int) {
	page, perPage = 1, 20
	if len(args) > 0 && args[0] > 0 {
		page = args[0]
	}
	if len(args) > 1 && args[1] > 0 {
		perPage = args[1]
	}
	if perPage > MaxPaginatePerPage {
		perPage = MaxPaginatePerPage
	}
	return page, perPage
}

func hasDistinctSelect(selects []string) bool {
	for _, s := range selects {
		lower := strings.ToLower(strings.TrimSpace(s))
		if strings.HasPrefix(lower, "distinct ") || strings.HasPrefix(lower, "distinct(") {
			return true
		}
	}
	return false
}

// paginateCount 统计满足条件的总行数。
//
// GORM 的 Count 在查询带有单个 Select 列时可能生成 COUNT(column)（忽略该列为 NULL 的行），
// 因此普通查询会移除 Select 影响，固定按 COUNT(*) 统计，同时清除调用方已附加的 Limit/Offset。
// 对 Distinct / GROUP BY 等需要按结果集去重或分组统计的查询，使用子查询包一层 COUNT(*)。
func paginateCount(db *gorm.DB) (int64, error) {
	stmt := db.Statement
	if stmt == nil {
		return 0, errors.New("db: Paginate called with *gorm.DB without Statement")
	}
	_, hasGroup := stmt.Clauses["GROUP BY"]
	if stmt.Distinct || hasDistinctSelect(stmt.Selects) || hasGroup {
		sub := db.Session(&gorm.Session{})
		delete(sub.Statement.Clauses, "ORDER BY")
		sub = sub.Limit(-1).Offset(-1)
		var count int64
		outer := db.Session(&gorm.Session{NewDB: true})
		if err := outer.Table("(?) AS _frm_paginate_count", sub).Count(&count).Error; err != nil {
			return 0, err
		}
		return count, nil
	}
	var count int64
	countDB := db.Session(&gorm.Session{}).Select("*").Limit(-1).Offset(-1)
	if err := countDB.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func paginateLinks(count int64, page, perPage int) (nextPage, prePage int) {
	if count > int64(page)*int64(perPage) {
		nextPage = page + 1
	}
	if page > 1 {
		prePage = page - 1
	}
	return nextPage, prePage
}

// paginateQuery 构造当前页查询：先清除调用方可能已有的 Limit/Offset，再设置分页参数。
func paginateQuery(db *gorm.DB, offset, perPage int) *gorm.DB {
	return db.Session(&gorm.Session{}).Limit(-1).Offset(-1).Offset(offset).Limit(perPage)
}

// Paginate 获取分页数据（非泛型旧版本，Data 仍为调用方传入的指针）。
//
// args 第一个参数为当前页码（默认 1），第二个参数为每页条数（默认 20，最大 MaxPaginatePerPage）。
// 总数按满足 WHERE 条件的行数统计：忽略调用方 Select 指定的查询列（始终 COUNT(*)），
// 并对 Distinct / GROUP BY 查询按去重/分组后的结果集统计总数。
// 查询结果仍会保留调用方的 Select 列；当页码超出范围时不会执行 Find，data 保持原值。
//
// Deprecated: 新代码请使用类型安全的 PaginateG[T]。
func Paginate(db *gorm.DB, data interface{}, args ...int) (*Pagination, error) {
	if db == nil {
		return nil, errors.New("db: Paginate called with nil *gorm.DB")
	}
	page, perPage := paginateParams(args)
	count, err := paginateCount(db)
	if err != nil {
		return nil, err
	}
	offset := (page - 1) * perPage
	if count > 0 && int64(offset) < count {
		if err := paginateQuery(db, offset, perPage).Find(data).Error; err != nil {
			return nil, err
		}
	}

	nextPage, prePage := paginateLinks(count, page, perPage)

	return &Pagination{
		Total:       count,
		CurrentPage: page,
		PerPage:     perPage,
		NextPage:    nextPage,
		PrePage:     prePage,
		Data:        data,
	}, nil
}

// PaginateG 获取分页数据并返回泛型结果 PageResult[T]，Data 为 []T 而不再是 interface{}。
//
// 示例：
//
//	page, err := db.PaginateG[User](gormDB.Model(&User{}).Where("status = ?", 1).Order("id DESC"), 2, 20)
//
// args 与 Paginate 相同：第一个参数页码（默认 1），第二个参数每页条数（默认 20，最大 MaxPaginatePerPage）。
// 保留调用方 Select 指定的查询列（仅影响返回字段），总数始终按 COUNT(*) 统计；
// Distinct / GROUP BY 查询使用子查询统计去重/分组后的总数。
// 页码超出范围或总数为 0 时不执行 Find，返回非 nil 的空切片（JSON 为 []）。
func PaginateG[T any](db *gorm.DB, args ...int) (*PageResult[T], error) {
	if db == nil {
		return nil, errors.New("db: PaginateG called with nil *gorm.DB")
	}
	page, perPage := paginateParams(args)
	count, err := paginateCount(db)
	if err != nil {
		return nil, err
	}
	data := make([]T, 0)
	offset := (page - 1) * perPage
	if count > 0 && int64(offset) < count {
		if err := paginateQuery(db, offset, perPage).Find(&data).Error; err != nil {
			return nil, err
		}
	}
	nextPage, prePage := paginateLinks(count, page, perPage)
	return &PageResult[T]{
		Total:       count,
		CurrentPage: page,
		PerPage:     perPage,
		NextPage:    nextPage,
		PrePage:     prePage,
		Data:        data,
	}, nil
}
