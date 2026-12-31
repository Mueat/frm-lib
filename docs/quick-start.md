# 快速开始

## 1. 安装

```bash
go get github.com/Mueat/frm-lib
```

## 2. 配置文件（config.toml）

TOML 字段名与 Go 结构体字段名一致（未加 tag）。

```toml
[log.app]
LogPath = "logs"
LogName = "app.log"
LogLevel = 1                 # zerolog: 0 Debug, 1 Info, 2 Warn, 3 Error
Default = true
RotationTime = 86400         # 秒，默认 24 小时
MaxAge = 604800              # 秒，默认 7 天；与 RotationCount 同时设置时 RotationCount 优先
AccessLogBody = false        # 默认不记录请求体，避免泄露敏感信息

[log.access]
LogPath = "logs"
LogName = "access.log"
LogLevel = 1
AccessLogFormat = '{"time":"$timestamp","method":"$method","path":"$request_uri","status":"$status","cost":"$request_time"}'

[mysql.main]
Host = "127.0.0.1:3306"
Username = "app"
Password = "your-password"
DBName = "app"
Charset = "utf8mb4"          # 默认 utf8mb4
Location = "Asia/Shanghai"   # 默认 Local
MaxOpen = 100                # 默认 100
MaxIdle = 10                 # 默认 10
ConnMaxLifetime = 3600       # 秒，默认 3600
SlowThreshold = 200          # 毫秒，默认 200
LogLevel = 2                 # gorm logger.LogLevel: 1 Silent, 2 Error, 3 Warn, 4 Info；0 默认 Warn(3)
Default = true
ConnectTimeout = 5           # 秒，默认 5
ReadTimeout = 30             # 秒，默认 30
WriteTimeout = 30            # 秒，默认 30
InterpolateParams = false    # 默认 false；设为 true 由驱动在客户端插值占位符（TOML 写 interpolateParams 亦可）

[redis.main]
Network = "tcp"
Addr = "127.0.0.1:6379"
Username = ""
Password = ""
DB = 0
Prefix = "app:"
PoolSize = 20
MinIdleConns = 2
IdleTimeout = 300            # 秒，映射为 go-redis ConnMaxIdleTime
Default = true
QueryCacheTTL = 3600         # 秒，Query/SaveQuery 默认 3600

[server]
Name = "demo"
Environment = "PRODUCTION"   # DEVELOPMENT / PRODUCTION / UAT / TESTING / CRASH
ListenAddr = ":8080"
ApiURLPrefix = "/api"
ReadHeaderTimeout = 5        # 秒，默认 5
ReadTimeout = 30             # 秒，默认 30
WriteTimeout = 60            # 秒，默认 60
IdleTimeout = 120            # 秒，默认 120
ShutdownTimeout = 10         # 秒，默认 10
MaxBodyBytes = 8388608       # 默认 8 MiB
# TrustedProxies = ["10.0.0.0/8", "127.0.0.1"]  # 不配置则完全不信任 X-Forwarded-For / X-Real-IP
```

> 注意：`LogLevel` 与 GORM 的 `LogLevel` 都是数字枚举，含义不同（见上）。`ServerConfig` 对应 `[server]` 表。

## 3. 示例 main.go

```go
package main

import (
	"time"

	"github.com/Mueat/frm-lib/cache"
	"github.com/Mueat/frm-lib/config"
	"github.com/Mueat/frm-lib/db"
	"github.com/Mueat/frm-lib/errors"
	"github.com/Mueat/frm-lib/http"
	"github.com/Mueat/frm-lib/log"
)

type Config struct {
	Log    map[string]log.LogConfig     `toml:"log"`
	Mysql  map[string]db.MysqlConfig    `toml:"mysql"`
	Redis  map[string]cache.RedisConfig `toml:"redis"`
	Server http.ServerConfig            `toml:"server"`
}

func main() {
	var conf Config
	if err := config.ParseConfig("./config.toml", &conf); err != nil {
		panic(err)
	}

	// 1. 日志
	if err := log.Init(conf.Log); err != nil {
		panic(err)
	}
	defer log.Close()

	// 2. MySQL
	if err := db.ConnectMysql(conf.Mysql); err != nil {
		panic(err)
	}
	defer db.CloseMysql()

	// 3. Redis（可选）
	if err := cache.InitRedis(conf.Redis); err != nil {
		panic(err)
	}
	defer cache.CloseRedis()

	// 4. HTTP 服务
	server := http.Init(conf.Server)
	server.SetLogger("access")

	server.Get("/ping", func(a *http.App) {
		a.Success("pong")
	})

	server.Post("/users", func(a *http.App) {
		name := a.GetBodyStr("name")
		if name == "" {
			a.Resp(nil, errors.Msg("name is required"))
			return
		}
		a.Success(map[string]interface{}{"name": name})
	})

	// Start 会阻塞，并在收到 SIGINT/SIGTERM 时优雅关闭。
	if err := server.Start(); err != nil {
		log.Error().Err(err).Msg("http server exited with error")
	}
}
```

## 4. 在业务 handler 中使用资源

```go
server.Get("/users/:id", func(a *http.App) {
	id := a.GetParam("id")

	gormDB := a.DefaultDB() // 等价于 db.GetMySql("")
	if gormDB == nil {
		a.Error(errors.System)
		return
	}
	var user struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	}
	if err := gormDB.Table("users").Select("id, name").Where("id = ?", id).Take(&user).Error; err != nil {
		a.Error(errors.NotFound)
		return
	}

	// Redis（未初始化或未命中时为 nil，必须判空）
	if rdb := a.DefaultRedis(); rdb != nil {
		_ = rdb.Set("user:"+id, user.Name, 60*time.Second)
	}

	a.Success(user)
})
```

响应结构统一为：

```json
{"code": 0, "msg": "success", "data": {}}
```

业务失败的 HTTP 状态码仍为 200，业务码在 `code` 字段中；只有传输层错误（如请求体超过 `MaxBodyBytes`）返回 HTTP 413。
