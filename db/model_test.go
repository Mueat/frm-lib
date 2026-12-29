package db

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type modelTestItem struct {
	ID   uint `gorm:"primarykey"`
	Name string
}

func (modelTestItem) TableName() string { return "items" }

func newMockGorm(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})
	return gdb, mock
}

func TestQueryDateValidRange(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT \\* FROM `items` WHERE `created_at` >= \\? AND `created_at` < \\?").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	var items []modelTestItem
	err := QueryDate(gdb.Model(&modelTestItem{}), "created_at", "date,2022-02-01,2022-02-28").Find(&items).Error
	if err != nil {
		t.Fatalf("Find error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("rows = %d, want 1", len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestQueryDateInvalidDateReturnsError(t *testing.T) {
	gdb, mock := newMockGorm(t)
	tx := QueryDate(gdb.Model(&modelTestItem{}), "created_at", "date,not-a-date,")
	if tx.Error == nil {
		t.Fatalf("invalid date should set error")
	}
	if len(tx.Statement.SQL.String()) != 0 {
		// 不应执行查询；这里仅确认没有预期之外的 SQL 被执行。
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestQueryDateInvalidColumnReturnsError(t *testing.T) {
	gdb, _ := newMockGorm(t)
	tx := QueryDate(gdb.Model(&modelTestItem{}), "created_at; DROP TABLE items", "date,2022-01-01,")
	if tx.Error == nil {
		t.Fatalf("invalid column should set error")
	}
	tx = QueryDate(gdb.Model(&modelTestItem{}), "", "date,2022-01-01,")
	if tx.Error == nil {
		t.Fatalf("empty column should set error")
	}
}

func TestQueryDateQuarter(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT \\* FROM `items` WHERE QUARTER\\(`created_at`\\) IN \\(\\?,\\?\\)").
		WithArgs(1, 4).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	var items []modelTestItem
	err := QueryDate(gdb.Model(&modelTestItem{}), "created_at", "quarter,1,4").Find(&items).Error
	if err != nil {
		t.Fatalf("Find error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("rows = %d, want 1", len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
	tx := QueryDate(gdb.Model(&modelTestItem{}), "created_at", "quarter,5")
	if tx.Error == nil {
		t.Fatalf("invalid quarter should set error")
	}
	tx = QueryDate(gdb.Model(&modelTestItem{}), "created_at", "month,1")
	if tx.Error == nil {
		t.Fatalf("unsupported type should set error")
	}
}

func TestQueryDateEmptyQueryNoop(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT \\* FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	var items []modelTestItem
	if err := QueryDate(gdb.Model(&modelTestItem{}), "created_at", "  ").Find(&items).Error; err != nil {
		t.Fatalf("Find error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("rows = %d", len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateNoArgs(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery("SELECT \\* FROM `items` LIMIT \\?").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2).AddRow(3))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}), &items)
	if err != nil {
		t.Fatalf("Paginate error: %v", err)
	}
	if page.Total != 3 || page.CurrentPage != 1 || page.PerPage != 20 || page.NextPage != 0 || page.PrePage != 0 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if len(items) != 3 {
		t.Fatalf("rows = %d", len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateSecondPage(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectQuery("SELECT \\* FROM `items` LIMIT \\? OFFSET \\?").
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(3).AddRow(4))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}), &items, 2, 2)
	if err != nil {
		t.Fatalf("Paginate error: %v", err)
	}
	if page.Total != 5 || page.CurrentPage != 2 || page.PerPage != 2 || page.NextPage != 3 || page.PrePage != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if len(items) != 2 {
		t.Fatalf("rows = %d", len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateOutOfRange(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}), &items, 5, 2)
	if err != nil {
		t.Fatalf("Paginate error: %v", err)
	}
	if page.Total != 2 || page.CurrentPage != 5 || page.NextPage != 0 || page.PrePage != 4 || len(items) != 0 {
		t.Fatalf("unexpected page: %+v items=%d", page, len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateLimitsPerPage(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}), &items, 1, 5000)
	if err != nil {
		t.Fatalf("Paginate error: %v", err)
	}
	if page.PerPage != MaxPaginatePerPage {
		t.Fatalf("PerPage = %d, want %d", page.PerPage, MaxPaginatePerPage)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateNilDB(t *testing.T) {
	var items []modelTestItem
	if _, err := Paginate(nil, &items); err == nil {
		t.Fatalf("nil db should return error")
	}
}

func TestPaginateWithSingleColumnSelectCountsRows(t *testing.T) {
	gdb, mock := newMockGorm(t)
	// 旧实现会把 Select("name") 带进 Count，生成 COUNT(`name`)，name 为 NULL 的行会被漏计。
	// 现在 Count 必须固定为 count(*)，而 Find 仍只查询 name 列。
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT `name` FROM `items` LIMIT \\?").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("alice").AddRow("bob"))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}).Select("name"), &items)
	if err != nil {
		t.Fatalf("Paginate with Select error: %v", err)
	}
	if page.Total != 2 || page.PerPage != 20 || len(items) != 2 {
		t.Fatalf("unexpected result: page=%+v items=%+v", page, items)
	}
	if items[0].Name != "alice" || items[1].Name != "bob" || items[0].ID != 0 {
		t.Fatalf("selected columns not preserved: %+v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateWithMultiColumnSelect(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery("SELECT `id`,`name` FROM `items` LIMIT \\? OFFSET \\?").
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "alice").AddRow(3, "bob"))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}).Select("id", "name"), &items, 2, 2)
	if err != nil {
		t.Fatalf("Paginate error: %v", err)
	}
	if page.Total != 3 || page.CurrentPage != 2 || page.NextPage != 0 || page.PrePage != 1 || len(items) != 2 {
		t.Fatalf("unexpected result: page=%+v items=%+v", page, items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateDistinctCountsDistinctRows(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM \\(SELECT DISTINCT `name` FROM `items`\\s*\\) AS _frm_paginate_count").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT DISTINCT `name` FROM `items` LIMIT \\?").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("alice").AddRow("bob"))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}).Distinct("name"), &items)
	if err != nil {
		t.Fatalf("Paginate distinct error: %v", err)
	}
	if page.Total != 2 || len(items) != 2 {
		t.Fatalf("unexpected distinct result: page=%+v items=%+v", page, items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateRawDistinctSelect(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM \\(SELECT DISTINCT name FROM `items`\\s*\\) AS _frm_paginate_count").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT DISTINCT name FROM `items` LIMIT \\?").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("alice"))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}).Select("DISTINCT name"), &items)
	if err != nil {
		t.Fatalf("Paginate raw distinct error: %v", err)
	}
	if page.Total != 1 || len(items) != 1 || items[0].Name != "alice" {
		t.Fatalf("unexpected raw distinct result: page=%+v items=%+v", page, items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateGroupByCountsGroups(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM \\(SELECT `name` FROM `items` GROUP BY `name`\\s*\\) AS _frm_paginate_count").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT `name` FROM `items` GROUP BY `name` LIMIT \\?").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("alice").AddRow("bob"))
	var items []modelTestItem
	page, err := Paginate(gdb.Model(&modelTestItem{}).Select("name").Group("name"), &items)
	if err != nil {
		t.Fatalf("Paginate group error: %v", err)
	}
	if page.Total != 2 || len(items) != 2 {
		t.Fatalf("unexpected group result: page=%+v items=%+v", page, items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateG(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectQuery("SELECT \\* FROM `items` LIMIT \\? OFFSET \\?").
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(3, "carol").AddRow(4, "dave"))
	page, err := PaginateG[modelTestItem](gdb.Model(&modelTestItem{}), 2, 2)
	if err != nil {
		t.Fatalf("PaginateG error: %v", err)
	}
	if page.Total != 5 || page.CurrentPage != 2 || page.PerPage != 2 || page.NextPage != 3 || page.PrePage != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if len(page.Data) != 2 || page.Data[0].Name != "carol" || page.Data[1].ID != 4 {
		t.Fatalf("unexpected typed data: %+v", page.Data)
	}
	b, err := json.Marshal(page)
	if err != nil {
		t.Fatalf("marshal PageResult: %v", err)
	}
	if !strings.Contains(string(b), `"data":[`) || !strings.Contains(string(b), `"pre_page":1`) {
		t.Fatalf("unexpected JSON: %s", b)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateGWithSelectAndEmptyResult(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	page, err := PaginateG[modelTestItem](gdb.Model(&modelTestItem{}).Select("name"), 1, 20)
	if err != nil {
		t.Fatalf("PaginateG error: %v", err)
	}
	if page.Total != 0 || page.Data == nil || len(page.Data) != 0 {
		t.Fatalf("unexpected empty page: %+v", page)
	}
	b, _ := json.Marshal(page)
	if !strings.Contains(string(b), `"data":[]`) {
		t.Fatalf("empty data should marshal as []: %s", b)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateGWithSelectSingleColumn(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT `name` FROM `items` LIMIT \\?").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("alice"))
	page, err := PaginateG[modelTestItem](gdb.Model(&modelTestItem{}).Select("name"), 1, 20)
	if err != nil {
		t.Fatalf("PaginateG error: %v", err)
	}
	if page.Total != 1 || len(page.Data) != 1 || page.Data[0].Name != "alice" {
		t.Fatalf("unexpected page: %+v", page)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateGPropagatesCountError(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").WillReturnError(errors.New("count boom"))
	if page, err := PaginateG[modelTestItem](gdb.Model(&modelTestItem{})); err == nil || page != nil {
		t.Fatalf("expected error and nil page, got page=%+v err=%v", page, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPaginateClearsCallerLimitAndOffset(t *testing.T) {
	gdb, mock := newMockGorm(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `items`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectQuery("SELECT `name` FROM `items` LIMIT \\? OFFSET \\?").
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("carol").AddRow("dave"))
	var items []modelTestItem
	// 调用方误带的是 Limit(1)/Offset(5)（例如复用了其他查询），Paginate 应自行控制分页。
	query := gdb.Model(&modelTestItem{}).Select("name").Limit(1).Offset(5)
	page, err := Paginate(query, &items, 2, 2)
	if err != nil {
		t.Fatalf("Paginate error: %v", err)
	}
	if page.Total != 5 || page.CurrentPage != 2 || len(items) != 2 {
		t.Fatalf("unexpected page: %+v items=%+v", page, items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
