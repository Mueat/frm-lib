# frm-lib 文档

`frm-lib` 是一个 Go 服务端基础库，基于 **Gin + GORM + go-redis v9 + zerolog**，提供配置、错误码、日志、MySQL、Redis、HTTP 封装、HTTP 客户端、验证码以及常用工具函数。

> 当前仅支持 **MySQL**。SQLite、LDAP、微信/微信支付/小程序相关模块与依赖均已移除。

## 环境要求

- Go **1.26.0** 及以上（见 `go.mod`；使用新工具链时 Go 会按需自动下载工具链）
- MySQL（5.7+ / 8.x）
- Redis（可选，v6+ 支持 Username）

## 包索引

| 包 | 作用 | 关键入口 | 文档 |
|---|---|---|---|
| `config` | 解析 TOML 配置 | `ParseConfig` | [config.md](config.md) |
| `errors` | 业务错误码与 `*Err` | `New`、`Code`、`Msg`、`AddErrors`、`ParseErrorsE` | [errors.md](errors.md) |
| `log` | zerolog + 日志轮转 | `Init`、`Close`、`Get`、`Hook` | [log.md](log.md) |
| `db` | MySQL（GORM）、自定义数据类型、分页/日期查询 | `ConnectMysql`、`CloseMysql`、`GetMySql`、`QueryDate`、`PaginateG[T]` | [db.md](db.md) |
| `cache` | Redis（go-redis v9） | `InitRedis`、`CloseRedis`、`GetRedis` | [cache.md](cache.md) |
| `http` | Gin 服务端封装 | `Init`、`ServerConfig`、`GinServer.Start`、`App` | [http.md](http.md) |
| `util` | 加密/JWT/PEM/文件/字符串/校验等工具 | 见文档 | [util-curl-captcha.md](util-curl-captcha.md) |
| `curl` | HTTP 客户端封装 | `New`、`Client.Do`、`BindResponse` | [util-curl-captcha.md](util-curl-captcha.md) |
| `captcha` | 图形验证码 | `InitCaptcha`、`GetCaptchaE` | [util-curl-captcha.md](util-curl-captcha.md) |

## 快速开始

最短路径见 [quick-start.md](quick-start.md)，完整初始化顺序：

1. `config.ParseConfig` 读取 TOML 到配置结构体；
2. `log.Init` → `defer log.Close()`；
3. `db.ConnectMysql` → `defer db.CloseMysql()`；
4. `cache.InitRedis` → `defer cache.CloseRedis()`（使用 Redis 时）；
5. `http.Init(conf)` 创建服务 → 注册路由/中间件 → `SetLogger` → `Start()`（内部处理 SIGINT/SIGTERM 优雅退出）；
6. 可选：`captcha.InitCaptcha(fontFile)`。

## 重要约定

- 所有全局注册表仍为**包级变量**（`config`、`pools`、`loggers`、`Errors`、`cap`、MySQL 连接表），内部使用 `sync.RWMutex` 保护，**不使用实例化对象**。请通过各包的 `Init*` / `Get*` / `Close*` / 读写函数访问，不要直接遍历或改写包内全局变量。
- 所有 `Init*` 均可重复调用：新配置全部成功后才替换旧资源并关闭旧资源；失败时返回 `error` 并保留旧资源。
- 资源必须 `Close`：`log.Close()`、`db.CloseMysql()`、`cache.CloseRedis()`。
- 本库不再使用 `log.Fatal` / `panic` 作为常规错误处理；调用方应检查返回的 `error` 与 `nil` 连接（如 `GetMySql` / `GetRedis` 未命中时返回 `nil`）。

## 文档目录

- [quick-start.md](quick-start.md) — 完整可运行示例与 TOML 配置
- [config.md](config.md) — 配置解析
- [errors.md](errors.md) — 错误码与错误字典生成
- [log.md](log.md) — 日志初始化、轮转、Hook 与关闭
- [db.md](db.md) — MySQL 连接、数据类型、QueryDate、Paginate
- [cache.md](cache.md) — Redis 连接池与查询缓存
- [http.md](http.md) — Gin 服务、路由、中间件、请求体、IP、访问日志、优雅关闭
- [util-curl-captcha.md](util-curl-captcha.md) — 工具函数、curl、验证码
- [migration-guide.md](migration-guide.md) — 从旧版本升级的破坏性变更与迁移步骤
- [development.md](development.md) — 测试、目录结构与开发约定
- [../skills/frm-lib/SKILL.md](../skills/frm-lib/SKILL.md) — 给 AI 的使用指南 Skill（红线、初始化模板、各包正确用法、常见陷阱）

## 测试与校验

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
```
