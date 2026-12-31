package db

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Mueat/frm-lib/log"
	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	defaultMaxOpen         = 100
	defaultMaxIdle         = 10
	defaultConnMaxLifetime = 3600 // 秒
	defaultSlowThreshold   = 200  // 毫秒
	defaultConnectTimeout  = 5    // 秒
	defaultReadTimeout     = 30   // 秒
	defaultWriteTimeout    = 30   // 秒
)

// 包级连接注册表，由 mysqlMu 保护。初始化前为 nil。
var (
	mysqlMu          sync.RWMutex
	mysqlConfigs     map[string]MysqlConfig
	mysqlConnections map[string]*gorm.DB
)

// openMysql 可在测试中替换，用于构造连接。
var openMysql = defaultOpenMysql

type MysqlConfig struct {
	Host            string
	Username        string
	Password        string
	DBName          string
	Charset         string
	Location        string
	MaxOpen         int64
	MaxIdle         int64
	ConnMaxLifetime int64 // 秒，<=0 时默认 3600
	SlowThreshold   int64 // 毫秒，<=0 时默认 200
	LogLevel        int64 // gorm logger.LogLevel，0 时默认 Warn
	Default         bool
	// 以下为可选连接超时，单位秒；<=0 时使用默认值。
	ConnectTimeout int64
	ReadTimeout    int64
	WriteTimeout   int64
	// InterpolateParams 是否由驱动在客户端插值 SQL 占位符；默认 false。
	// 开启后可减少预编译往返，但不兼容 multiStatements 及部分不安全 collation。
	InterpolateParams bool
}

// buildMysqlConfig 校验配置并生成 go-sql-driver 配置。
func buildMysqlConfig(conf MysqlConfig) (*gomysql.Config, error) {
	if conf.Host == "" {
		return nil, errors.New("db: mysql host is empty")
	}
	if conf.Username == "" {
		return nil, errors.New("db: mysql username is empty")
	}
	if conf.DBName == "" {
		return nil, errors.New("db: mysql database name is empty")
	}
	charset := conf.Charset
	if charset == "" {
		charset = "utf8mb4"
	}
	loc := time.Local
	if conf.Location != "" {
		l, err := time.LoadLocation(conf.Location)
		if err != nil {
			return nil, fmt.Errorf("db: invalid mysql location %q: %w", conf.Location, err)
		}
		loc = l
	}
	connectTimeout := conf.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = defaultConnectTimeout
	}
	readTimeout := conf.ReadTimeout
	if readTimeout <= 0 {
		readTimeout = defaultReadTimeout
	}
	writeTimeout := conf.WriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = defaultWriteTimeout
	}

	mc := gomysql.NewConfig()
	mc.User = conf.Username
	mc.Passwd = conf.Password
	mc.Net = "tcp"
	mc.Addr = conf.Host
	mc.DBName = conf.DBName
	mc.ParseTime = true
	mc.Loc = loc
	mc.Timeout = time.Duration(connectTimeout) * time.Second
	mc.ReadTimeout = time.Duration(readTimeout) * time.Second
	mc.WriteTimeout = time.Duration(writeTimeout) * time.Second
	mc.AllowNativePasswords = true
	mc.InterpolateParams = conf.InterpolateParams
	// go-sql-driver v1.9+ 将连接字符集放在 Config.charsets（由 Charset Option 设置），
	// 不能再写入 Params["charset"]，否则会被拼成 "SET charset = ..." 而不是 "SET NAMES ..."。
	if err := mc.Apply(gomysql.Charset(charset, "")); err != nil {
		return nil, fmt.Errorf("db: invalid mysql charset %q: %w", charset, err)
	}
	return mc, nil
}

func newMysqlLogger(conf MysqlConfig) logger.Interface {
	slowThreshold := conf.SlowThreshold
	if slowThreshold <= 0 {
		slowThreshold = defaultSlowThreshold
	}
	level := logger.LogLevel(conf.LogLevel)
	if level == 0 {
		level = logger.Warn
	}
	return logger.New(
		DBLogger{},
		logger.Config{
			SlowThreshold: time.Duration(slowThreshold) * time.Millisecond,
			LogLevel:      level,
			Colorful:      false,
		},
	)
}

func defaultOpenMysql(conf MysqlConfig) (*gorm.DB, error) {
	mc, err := buildMysqlConfig(conf)
	if err != nil {
		return nil, err
	}
	connector, err := gomysql.NewConnector(mc)
	if err != nil {
		return nil, fmt.Errorf("db: create mysql connector: %w", err)
	}
	sqlDB := sql.OpenDB(connector)
	maxOpen := int(conf.MaxOpen)
	if maxOpen <= 0 {
		maxOpen = defaultMaxOpen
	}
	maxIdle := int(conf.MaxIdle)
	if maxIdle <= 0 {
		maxIdle = defaultMaxIdle
		if maxIdle > maxOpen {
			maxIdle = maxOpen
		}
	}
	lifetime := conf.ConnMaxLifetime
	if lifetime <= 0 {
		lifetime = defaultConnMaxLifetime
	}
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(time.Duration(lifetime) * time.Second)

	gdb, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB}), &gorm.Config{
		Logger: newMysqlLogger(conf),
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: open mysql: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: ping mysql: %w", err)
	}
	log.Info().Str("type", "Database").Str("lib", "db").Str("method", "ConnectMysql").Str("host", conf.Host).Str("database", conf.DBName).Msg("mysql connected")
	return gdb, nil
}

// ConnectMysql 连接到 mysql。可重复调用：全部新连接成功后原子替换旧连接并关闭旧连接；
// 任意连接失败时返回错误且保留原有连接。
func ConnectMysql(confs map[string]MysqlConfig) error {
	if len(confs) == 0 {
		return errors.New("db: mysql configs is empty")
	}
	newConnections := make(map[string]*gorm.DB, len(confs))
	for name, conf := range confs {
		gdb, err := openMysql(conf)
		if err != nil {
			closeGormDBs(newConnections)
			return fmt.Errorf("db: connect mysql %q: %w", name, err)
		}
		newConnections[name] = gdb
	}

	newConfigs := make(map[string]MysqlConfig, len(confs))
	for name, conf := range confs {
		newConfigs[name] = conf
	}

	mysqlMu.Lock()
	oldConnections := mysqlConnections
	mysqlConfigs = newConfigs
	mysqlConnections = newConnections
	mysqlMu.Unlock()

	closeGormDBs(oldConnections)
	return nil
}

func closeGormDBs(conns map[string]*gorm.DB) {
	for _, gdb := range conns {
		if gdb == nil {
			continue
		}
		sqlDB, err := gdb.DB()
		if err == nil && sqlDB != nil {
			_ = sqlDB.Close()
		}
	}
}

// CloseMysql 关闭并清空全部 mysql 连接，可重复调用。
func CloseMysql() error {
	mysqlMu.Lock()
	oldConnections := mysqlConnections
	mysqlConnections = nil
	mysqlConfigs = nil
	mysqlMu.Unlock()

	var firstErr error
	for name, gdb := range oldConnections {
		if gdb == nil {
			continue
		}
		sqlDB, err := gdb.DB()
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("db: get sql.DB for %q: %w", name, err)
			}
			continue
		}
		if err := sqlDB.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("db: close mysql %q: %w", name, err)
		}
	}
	return firstErr
}

// GetMySql 按名称获取连接；name 为空时返回 Default=true 的连接。
// 显式指定了不存在的名称时返回 nil，不会静默回退到默认连接。
func GetMySql(name string) *gorm.DB {
	mysqlMu.RLock()
	defer mysqlMu.RUnlock()
	if name != "" {
		return mysqlConnections[name]
	}
	for k, conf := range mysqlConfigs {
		if conf.Default {
			return mysqlConnections[k]
		}
	}
	return nil
}

// GetDefaultMysql 获取默认连接。
func GetDefaultMysql() *gorm.DB {
	return GetMySql("")
}

// GetMysqlConfigs 返回全部配置的副本。
func GetMysqlConfigs() map[string]MysqlConfig {
	mysqlMu.RLock()
	defer mysqlMu.RUnlock()
	rst := make(map[string]MysqlConfig, len(mysqlConfigs))
	for k, v := range mysqlConfigs {
		rst[k] = v
	}
	return rst
}

// GetMysqlConfig 获取指定名称的配置；不存在时返回零值。
func GetMysqlConfig(name string) MysqlConfig {
	mysqlMu.RLock()
	defer mysqlMu.RUnlock()
	return mysqlConfigs[name]
}

// IsMysqlConnected 报告是否已存在指定名称的连接（name 为空表示任意默认连接）。
func IsMysqlConnected(name string) bool {
	return GetMySql(name) != nil
}
