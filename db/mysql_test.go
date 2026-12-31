package db

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestBuildMysqlConfig(t *testing.T) {
	conf := MysqlConfig{
		Host:     "127.0.0.1:3306",
		Username: "user",
		Password: "p@ss:word/with?special",
		DBName:   "app",
		Location: "Asia/Shanghai",
	}
	mc, err := buildMysqlConfig(conf)
	if err != nil {
		t.Fatalf("buildMysqlConfig error: %v", err)
	}
	if mc.User != "user" || mc.Passwd != conf.Password || mc.DBName != "app" {
		t.Fatalf("unexpected driver config: %+v", mc)
	}
	if !mc.ParseTime || mc.Loc == nil || mc.Loc.String() != "Asia/Shanghai" {
		t.Fatalf("parseTime/location not set: %+v", mc)
	}
	if dsn := mc.FormatDSN(); !strings.Contains(dsn, "charset=utf8mb4") {
		t.Fatalf("default charset not applied: %s", dsn)
	}
	if mc.Timeout != 5*time.Second || mc.ReadTimeout != 30*time.Second || mc.WriteTimeout != 30*time.Second {
		t.Fatalf("unexpected timeouts: %v %v %v", mc.Timeout, mc.ReadTimeout, mc.WriteTimeout)
	}

	if _, err := buildMysqlConfig(MysqlConfig{}); err == nil {
		t.Fatalf("empty host should error")
	}
	if _, err := buildMysqlConfig(MysqlConfig{Host: "h", Username: "u", DBName: "d", Location: "No/Such_Zone"}); err == nil {
		t.Fatalf("invalid location should error")
	}
	if _, err := buildMysqlConfig(MysqlConfig{Host: "h", Username: "u", DBName: "d", Charset: "latin1", MaxOpen: 1}); err != nil {
		t.Fatalf("explicit charset error: %v", err)
	}
}

func TestBuildMysqlConfigInterpolateParams(t *testing.T) {
	base := MysqlConfig{Host: "h", Username: "u", DBName: "d"}

	mc, err := buildMysqlConfig(base)
	if err != nil {
		t.Fatalf("buildMysqlConfig default error: %v", err)
	}
	if mc.InterpolateParams {
		t.Fatalf("InterpolateParams should default to false")
	}

	base.InterpolateParams = true
	mc, err = buildMysqlConfig(base)
	if err != nil {
		t.Fatalf("buildMysqlConfig true error: %v", err)
	}
	if !mc.InterpolateParams {
		t.Fatalf("InterpolateParams=true was not passed to mysql driver config")
	}

	base.InterpolateParams = false
	mc, err = buildMysqlConfig(base)
	if err != nil {
		t.Fatalf("buildMysqlConfig false error: %v", err)
	}
	if mc.InterpolateParams {
		t.Fatalf("InterpolateParams=false was not passed to mysql driver config")
	}
}

func TestBuildMysqlConfigCharsetUsesDriverOption(t *testing.T) {
	conf := MysqlConfig{Host: "127.0.0.1:3306", Username: "u", DBName: "d", InterpolateParams: true}
	mc, err := buildMysqlConfig(conf)
	if err != nil {
		t.Fatalf("buildMysqlConfig error: %v", err)
	}
	if _, ok := mc.Params["charset"]; ok {
		t.Fatalf("charset must be set through mysql.Charset option, not Params: %+v", mc.Params)
	}
	if _, err := gomysql.NewConnector(mc); err != nil {
		t.Fatalf("NewConnector with default utf8mb4 should succeed: %v", err)
	}

	// gbk 是 go-sql-driver 标记的不安全字符集：只有真正通过 Config.charsets 设置时，
	// InterpolateParams=true 才会在 NewConnector 阶段被驱动拒绝。
	conf.Charset = "gbk"
	mc, err = buildMysqlConfig(conf)
	if err != nil {
		t.Fatalf("buildMysqlConfig gbk error: %v", err)
	}
	if _, err := gomysql.NewConnector(mc); err == nil {
		t.Fatalf("NewConnector should reject unsafe charset gbk when InterpolateParams=true")
	}
}

func TestConnectMysqlLifecycle(t *testing.T) {
	orig := openMysql
	defer func() { openMysql = orig }()
	var opened []*sql.DB
	openMysql = func(conf MysqlConfig) (*gorm.DB, error) {
		if conf.Host == "fail" {
			return nil, errors.New("dial failed")
		}
		smdb, mock, err := sqlmock.New()
		if err != nil {
			return nil, err
		}
		mock.ExpectClose()
		gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: smdb, SkipInitializeWithVersion: true}), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Silent),
		})
		if err != nil {
			_ = smdb.Close()
			return nil, err
		}
		opened = append(opened, smdb)
		return gdb, nil
	}
	defer func() { _ = CloseMysql() }()

	conf := map[string]MysqlConfig{
		"main":    {Host: "127.0.0.1:3306", Username: "u", DBName: "d", Default: true},
		"replica": {Host: "127.0.0.1:3307", Username: "u", DBName: "d"},
	}
	if err := ConnectMysql(conf); err != nil {
		t.Fatalf("ConnectMysql error: %v", err)
	}
	first := GetMySql("main")
	if first == nil || GetMySql("replica") == nil {
		t.Fatalf("connections not registered")
	}
	if GetMySql("") != first {
		t.Fatalf("default connection mismatch")
	}
	if GetMySql("typo") != nil {
		t.Fatalf("unknown name must not silently fall back to default")
	}
	if GetMysqlConfig("typo").Host != "" {
		t.Fatalf("unknown config should be zero value")
	}
	cfgs := GetMysqlConfigs()
	cfgs["main"] = MysqlConfig{Host: "mutated"}
	if GetMysqlConfig("main").Host == "mutated" {
		t.Fatalf("GetMysqlConfigs must return a copy")
	}
	if !IsMysqlConnected("main") || !IsMysqlConnected("") || IsMysqlConnected("typo") {
		t.Fatalf("IsMysqlConnected results unexpected")
	}

	// 重复初始化：连接应被替换，旧连接被关闭。
	if err := ConnectMysql(conf); err != nil {
		t.Fatalf("second ConnectMysql error: %v", err)
	}
	second := GetMySql("main")
	if second == nil || second == first {
		t.Fatalf("re-init did not replace connection")
	}
	if len(opened) != 4 {
		t.Fatalf("opened connections = %d, want 4", len(opened))
	}
	if err := opened[0].Ping(); err == nil {
		t.Fatalf("old mysql connection should be closed after re-init")
	}

	// 新配置失败时保留旧连接。
	failed := map[string]MysqlConfig{"bad": {Host: "fail"}}
	if err := ConnectMysql(failed); err == nil {
		t.Fatalf("ConnectMysql with failing host should error")
	}
	if GetMySql("main") != second || GetMySql("replica") == nil {
		t.Fatalf("existing connections should be preserved on failure")
	}
	if GetMySql("bad") != nil {
		t.Fatalf("failed connection must not be registered")
	}

	if err := CloseMysql(); err != nil {
		t.Fatalf("CloseMysql error: %v", err)
	}
	if GetMySql("main") != nil || GetMySql("") != nil || GetMysqlConfig("main").Host != "" {
		t.Fatalf("connections/configs should be cleared after CloseMysql")
	}
	// 关闭后仍可拿到 sql.DB，但 Ping 应失败。
	sqlDB, err := second.DB()
	if err == nil {
		if err := sqlDB.Ping(); err == nil {
			t.Fatalf("closed mysql connection should not ping successfully")
		}
	}
	if err := CloseMysql(); err != nil {
		t.Fatalf("second CloseMysql should be a no-op: %v", err)
	}
}

func TestConnectMysqlEmptyConfigs(t *testing.T) {
	if err := ConnectMysql(nil); err == nil {
		t.Fatalf("empty configs should error")
	}
}
