# frm-lib

Go 服务端基础库，基于 **Gin + GORM + go-redis v9 + zerolog**，提供配置、错误码、日志、MySQL、Redis、HTTP 封装、HTTP 客户端、验证码与常用工具函数。

> 当前只支持 **MySQL**。SQLite、LDAP、微信/微信支付/小程序模块已移除。
> 工具链：Go **1.26.0**（见 `go.mod`）。

## 包一览

| 包 | 作用 |
|---|---|
| `config` | TOML 配置解析 |
| `errors` | 业务错误码、`*Err`、错误字典生成（`ParseErrorsE`） |
| `log` | zerolog 日志、轮转、Hook、`Close` |
| `db` | MySQL（GORM）、`QueryDate`、`Paginate`、自定义数据类型 |
| `cache` | Redis（go-redis v9）连接池与查询缓存 |
| `http` | Gin 服务端封装、请求/响应、访问日志、优雅关闭 |
| `util` | 加密/JWT/PEM、字符串、文件、校验、AST 等工具 |
| `curl` | HTTP 客户端封装（重试/超时绑定） |
| `captcha` | 图形验证码（crypto/rand 答案） |

## 快速开始

```go
if err := log.Init(logConfs); err != nil { panic(err) }
defer log.Close()

if err := db.ConnectMysql(mysqlConfs); err != nil { panic(err) }
defer db.CloseMysql()

if err := cache.InitRedis(redisConfs); err != nil { panic(err) }
defer cache.CloseRedis()

server := http.Init(serverConf)
server.SetLogger("access") // 必须在注册路由/Use 之前调用
server.Get("/ping", func(a *http.App) { a.Success("pong") })
if err := server.Start(); err != nil { log.Error().Err(err).Msg("server exit") }
```

完整示例与 TOML 配置见 [docs/quick-start.md](docs/quick-start.md)。

## 文档

- [docs/README.md](docs/README.md) — 文档总览
- [docs/quick-start.md](docs/quick-start.md) — 快速开始
- [docs/config.md](docs/config.md) — 配置
- [docs/errors.md](docs/errors.md) — 错误码
- [docs/log.md](docs/log.md) — 日志
- [docs/db.md](docs/db.md) — MySQL 数据层
- [docs/cache.md](docs/cache.md) — Redis
- [docs/http.md](docs/http.md) — HTTP 服务
- [docs/util-curl-captcha.md](docs/util-curl-captcha.md) — 工具库 / curl / 验证码
- [docs/migration-guide.md](docs/migration-guide.md) — 旧版本升级与破坏性变更
- [docs/development.md](docs/development.md) — 测试与开发约定

## AI 使用 Skill

仓库内置给 AI 的使用指南：[skills/frm-lib/SKILL.md](skills/frm-lib/SKILL.md)。在让 AI 编写/修改使用本库的代码前加载它，可避免使用已删除模块、错误初始化顺序和常见陷阱。

## 测试

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

## 约定

- 所有全局注册表（MySQL 连接表、Redis `pools`、`loggers`/`configs`、`Errors`、验证码 `cap`、HTTP 配置）保持**包级变量**，内部使用 `sync.RWMutex` 保护，不使用实例化对象；请通过 `Init*`/`Get*`/`Close*` 访问。
- `Init*` 可重复调用，全部成功才替换旧资源；失败返回 `error` 并保留旧资源。
- 进程退出前必须调用 `log.Close()`、`db.CloseMysql()`、`cache.CloseRedis()`。
- 默认不信任 `X-Forwarded-For`/`X-Real-IP`，部署在代理后需配置 `http.ServerConfig.TrustedProxies`。
