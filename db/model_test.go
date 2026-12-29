package db

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type modelTestItem struct {
	ID uint `gorm:"primarykey"`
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
