# 开发与测试

## 命令

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...      # 需要 CGO/竞态检测器支持
go mod tidy
```

当前仓库包含的测试（不依赖真实 MySQL/Redis，除可选字体外均可离线运行）：

| 包 | 测试文件 | 覆盖内容 |
|---|---|---|
| `db` | `datatype_test.go`、`model_test.go`、`mysql_test.go` | 自定义类型编解码/NULL、QueryDate、Paginate、ConnectMysql 生命周期（sqlmock） |
| `cache` | `redis_test.go` | Init/Close、失败回滚、基本命令、查询缓存与 TTL、损坏缓存（miniredis） |
| `log` | `log_test.go` | Init/Close、轮转文件、Hook、失败保留旧日志 |
| `errors` | `errors_test.go` | Err/Unwrap、字典并发安全、ParseErrors 常量解析、Markdown 转义 |
| `config` | `config_test.go` | TOML 解析与错误 |
| `http` | `server_test.go` | 中间件顺序、前缀、PATCH、IP 信任、Resp 错误、413、访问日志格式与脱敏 |
| `util` | `string_test.go`、`file_test.go`、`security_test.go` | 字符串/校验/数组/文件/网络修复、AES/JWT/PEM/AST |
| `curl` | `client_test.go` | 各 HTTP 方法、请求体编码、重试语义、BindResponse |
| `captcha` | `captcha_test.go` | 随机答案、错误路径、并发与 JSON 脱敏（有系统字体时生成真实图片） |

## 目录结构

```text
.
├── main.go                 # 占位 main（仅打印 test），库代码不依赖它
├── config/                 # TOML 配置
├── errors/                 # 错误码、Err、错误字典生成
├── log/                    # zerolog + 文件轮转
├── db/                     # MySQL（GORM）、分页/日期查询、自定义类型
├── cache/                  # Redis（go-redis v9）连接池与查询缓存
├── http/                   # Gin 服务封装、请求/响应、IP 解析、优雅关闭
├── util/                   # 工具函数（字符串/文件/加密/JWT/PEM/AST 等）
├── curl/                   # HTTP 客户端封装
├── captcha/                # 图形验证码
├── docs/                   # 使用文档（本目录）
└── skills/frm-lib/SKILL.md # 给 AI 的使用指南 Skill
```

## 设计约定（重要）

1. **不使用实例化对象模式**：`config`（HTTP 服务配置）、`pools`（Redis 连接池表）、`loggers`/`configs`、`Errors` 字典、`cap`（验证码实例）、MySQL 连接表/配置表全部保留包级变量，通过 `sync.RWMutex` 保护；对外通过 `Init*` / `Get*` / `Close*` / 读写函数操作。
2. **可重复初始化 + 失败回滚**：`log.Init`、`db.ConnectMysql`、`cache.InitRedis`、`http.Init` 可重复调用；`Init*` 使用局部变量构建新资源，全部成功后再加锁替换旧资源并关闭旧资源；失败返回 `error` 并保留旧资源。
3. **明确 Close**：`log.Close`、`db.CloseMysql`、`cache.CloseRedis` 必须由进程退出流程调用；`GinServer.Start` 内置信号优雅关闭。
4. **库代码不 `log.Fatal`/`panic`**（除了已明确保留的兼容包装 `errors.ParseErrors`、`config.ParseConfig` 返回错误等）；通过返回 `error` 报告。
5. **显式名称不静默回退默认**：`db.GetMySql(name)`、`cache.GetRedis(name)`、`log.Get(name)` 对显式不存在的名称不再返回默认资源（`log` 返回 stderr 兜底 logger）；只有名称 `""` 才使用 `Default=true`。
6. **敏感信息不落日志**：访问日志默认不记录请求体；HTTP Bind 错误、Redis 值、MySQL 密码、PEM 私钥内容均不进入日志/错误文本。
7. **安全默认值**：不信任任何代理头（需配置 `TrustedProxies`）；请求体默认 8 MiB 上限；JWT 使用恒定时间签名比较与随机 `jti`；AES 解密校验输入；验证码答案不随 JSON 输出。
8. **文档必须与实现同步**：修改公开 API、默认值或行为时，同步更新 `docs/` 下对应文档与 `skills/frm-lib/SKILL.md`。
9. **新增数据库迁移文件**：如业务项目产生 SQL 迁移，按 Orbit 规范登记到任务 `relatedMigrations`；本库本身不包含业务表迁移。

## 依赖说明

- 运行依赖：gin、gorm + mysql driver、go-redis v9、zerolog、file-rotatelogs、BurntSushi/toml、x/crypto、go-httpclient、afocus/captcha。
- 仅测试依赖：`github.com/DATA-DOG/go-sqlmock`、`github.com/alicebob/miniredis/v2`。
- 已移除：gorm sqlite 驱动、go-ldap、wechatpay-go、facebookgo/grace、lestrrat/go-file-rotatelogs（旧路径）。
- 当前 `go.mod` 的 `go` 指令为 `1.26.0`；升级依赖后请重新运行全部测试与 `go vet`。
