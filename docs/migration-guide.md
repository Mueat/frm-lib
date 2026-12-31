# 升级迁移指南（旧版本 → 当前版本）

本次改造包含模块删除、依赖升级、API 行为修正与安全加固。升级现有项目时请按下面清单逐项检查。

## 1. 已删除的模块与依赖

| 删除内容 | 替代方案 |
|---|---|
| SQLite：`db/sqlite.go`、`SqliteConfig`、`ConnectSqlite`、`GetSqlite` | 仅支持 MySQL：`db.ConnectMysql` / `db.GetMySql` |
| LDAP：`util/ldap.go`（`LdapLogin`、`LdapConfig`、`LdapUser`、`LdapAttributes`） | 业务侧改用其他认证方案或自行实现 |
| 微信：整个 `weixin` 包（`Api`、`WeApp`、`PayConf`、`AuthResp` 等） | 业务侧自行集成官方 SDK |
| 不再需要的依赖 | go-ldap、wechatpay-go、gorm sqlite、facebookgo/grace、lestrrat/go-file-rotatelogs（旧包）已从 go.mod 移除 |

执行 `go mod tidy` 清理业务项目里不再使用的间接依赖。

## 2. 工具链与依赖版本

- `go.mod` 的 `go` 指令升至 **1.26.0**（gin v1.13.0 / gorm v1.31.2 等最新依赖要求）；CI 与开发机需使用 Go 1.26 或允许 `GOTOOLCHAIN=auto` 自动下载。
- 主要升级：gin `v1.7.3 → v1.13.0`、gorm `v1.21.12 → v1.31.2`、gorm mysql 驱动 `v1.1.1 → v1.6.1`、go-sql-driver/mysql `→ v1.11.0`、go-redis `v8.11.2 → github.com/redis/go-redis/v9 v9.24.1`、zerolog `v1.23.0 → v1.35.1`、BurntSushi/toml `v0.3.1 → v1.6.0`、x/crypto `→ v0.62.0`、afocus/captcha 更新到最新伪版本、ddliu/go-httpclient `v0.6.9 → v0.7.1`。
- 日志轮转改为 `github.com/lestrrat-go/file-rotatelogs v2.4.0+incompatible`；优雅关闭改用标准库 `net/http` 的 `Shutdown`，移除 `facebookgo/grace`。

## 3. 数据库（db）

- `ConnectMysql(confs)` 现在返回 `error`（旧调用作为语句仍可编译，但请处理错误），不再 `log.Fatal`/`panic`。支持重复调用；新配置全部成功才替换并关闭旧连接，失败保留旧连接。
- 新增 `CloseMysql() error`、`IsMysqlConnected(name)`；`GetMysqlConfigs()` 返回副本。
- `GetMySql("不存在的名字")` 返回 `nil`（旧版本静默回退到默认连接）。请判空或修正名称；只有 `""` 才返回 Default 连接。
- 连接池默认值：`MaxOpen=100`、`MaxIdle=10`（且不超过 MaxOpen）、`ConnMaxLifetime=3600s`、`SlowThreshold=200ms`、`LogLevel=Warn(3)`、`Charset=utf8mb4`、`Location=Local`、连接/读/写超时 `5s/30s/30s`。新增可选配置 `ConnectTimeout/ReadTimeout/WriteTimeout`。
- 新增可选配置 `MysqlConfig.InterpolateParams`（TOML 可写 `interpolateParams = true/false`，默认 false），连接时透传到 go-sql-driver 的 `mysql.Config.InterpolateParams`。
- 修复：go-sql-driver v1.11 下 `Charset` 通过驱动的 `mysql.Charset(charset, "")` Option 设置（连接时执行 `SET NAMES <charset>`），不再写入 `Config.Params["charset"]`（该写法会被拼成 `SET charset = ...`，导致连接失败或字符集不生效）。
- 数据类型的**存储语义发生变化**（旧版本有 bug）：
  - `DataTypeJson.Value()` 旧版本非空值存成 NULL、空值存 `"null"`；现在非空合法 JSON 存 JSON 文本，空值存 SQL NULL，非法 JSON 返回 error。历史数据若已被写入 NULL/`"null"` 需自行修复。
  - `DataTypeNumbers.Scan` 现在会校验非法元素并返回 error，同时支持 JSON 数组 `[1,2,3]` 与逗号分隔；旧版本静默丢非法值。
  - `DataTypeDate` / `DataTypeDateStamp` 的 `UnmarshalJSON` 不再 panic；支持更多字符串格式。
- `QueryDate` 修复了旧版本条件写反（合法日期不生效、非法日期生效）；现在参数非法会通过返回的 `*gorm.DB.Error` 报错，列名会校验并加反引号；日期按 `time.Local` 解析。
- `Paginate` 支持不传参数（旧版本 `args[0]` 越界 panic）；单页上限 `MaxPaginatePerPage=1000`；页码越界不执行 Find；`db==nil` 返回 error。成功/失败语义其余保持一致；`PrePage`/`pre_page` 字段名保留。
- **`Paginate` 总数统计修正**：查询带单个 `Select` 列时 GORM 原生 Count 会变成 `COUNT(column)` 并漏掉 NULL 行，现在统一按 `COUNT(*)` 统计（不影响 Find 仍只返回指定列）；带 `Distinct` / `Select("DISTINCT ...")` / `GROUP BY` 的查询改用子查询按去重/分组后的结果统计；调用方已有的 `Limit/Offset` 会被清除后重新应用分页参数。
- **新增泛型分页 `PaginateG[T]` 与 `PageResult[T]`**：`Data []T` 强类型，推荐替代旧的 `Paginate`/`Pagination`（旧 API 仍保留并标记 Deprecated，可逐步迁移）。示例见 `docs/db.md`。

## 4. Redis（cache）

- 底层升级到 `github.com/redis/go-redis/v9`。**业务项目如果直接使用 `Pools.GetClient()` 返回的客户端，需将 import 改为 `github.com/redis/go-redis/v9`**（v9 的 ZAdd 等 API 与 v8 有差异）。
- `InitRedis(configs)` 现在返回 `error`，会 Ping 校验并支持重复初始化/失败回滚；新增 `CloseRedis()`。
- `GetRedis("不存在")` 返回 `nil`，不再静默用 Default；使用前判空。
- `Query/SaveQuery`：
  - 旧版本 hash field 只与字段数量有关、不包含字段值，会造成不同参数串缓存；新版本 field 由所有字段值编码生成，**不兼容旧缓存键**（旧缓存过期即可）。
  - `Query` 未命中返回 `cache.ErrCacheNotFound`（可用 `errors.Is` 判断）；缓存内容损坏返回解码 error。
  - `SaveQuery` 现在为 hash 设置 TTL：`RedisConfig.QueryCacheTTL` 秒，默认 3600 秒。
- `RedisConfig.IdleTimeout` 仍为秒，映射到 v9 的 `ConnMaxIdleTime`。
- Redis 内部日志不再输出 value 等敏感信息。

## 5. 日志（log）

- `log.Init(confs)` 现在返回 `error`，不再 panic；可重复调用（失败保留旧日志）。
- 新增 `log.Close() error`，用于释放日志文件句柄。
- 修复 `Hook` 不生效（旧版本值拷贝丢弃返回值）。
- 轮转：`LogName` 不含 `%` 时实际文件名变为 `LogName.YYYYMMDDHHMMSS`（旧版本不轮转，固定写原文件名）。如监控/采集依赖固定文件名，请把 `LogName` 改为带 `%` 的 strftime 格式或调整采集规则。新增 `RotationTime`、`MaxAge`、`RotationCount`、`AccessLogBody` 配置。
- `Get("显式不存在的名字")` 返回 stderr 兜底 logger，不再静默使用默认日志；`Get("")` 仍返回 Default。

## 6. HTTP

- 移除 `facebookgo/grace`：`GinServer.Start()` 改用标准库 `http.Server`，新增超时配置与 `ShutdownTimeout`，收到 SIGINT/SIGTERM 时优雅关闭；返回监听/关闭错误。
- **默认不信任 `X-Forwarded-For`/`X-Real-IP`**。`Request.GetIP()` 与访问日志 `$client_ip` 仅在直连地址命中 `ServerConfig.TrustedProxies` 时解析代理头。部署在反向代理后的服务必须配置 `TrustedProxies`，否则会拿到代理 IP（可能影响基于 IP 的 JWT 校验、限流、审计）。
- 修复 `Use`/`Group` 同时注册多个中间件时只执行最后一个的问题；修复 `AccessLogFormat` 判断反转导致自定义格式不生效的问题。
- `ApiURLPrefix` 现在同时作用于 `Handle/Get/Post` 与 `Group`，并正确处理斜杠（不再出现 `/apiusers`）。
- 请求体：新增 PATCH 支持；最大 `MaxBodyBytes`（默认 8MiB），超出返回 HTTP 413；`Request.GetBody()` 在未经过中间件时返回 nil 不 panic；`Bind` 失败不再把请求体写入日志。
- `Response.Resp`：非 nil 错误一律按错误返回（旧版本 `errors.New` 生成的 `Code=0` 会被当成功）；`errors.New` 现在设置 `Code=System`。
- `Request.GetBodyInt64` 支持 `json.Number`、数字字符串并检查 float 范围；`GetQueryInt64` 使用 64 位解析。`BodyBind` 的缺 key 错误改为 `ErrBodyKeyNotFound`（消息 `bodyKeyNotFound`）。
- `errors.GetErrorMsg` 未定义文案改为 `UnknownError`；`App.Error` 使用它（旧版本是 `Unkonw Error`）。
- `IsProdcution()` 保留兼容，新增正确拼写 `IsProduction()`。
- 访问日志仍默认输出全部字段（若未配置 AccessLogFormat），但 `$body` 仅在 `AccessLogBody=true` 时输出。

## 7. 错误（errors）

- `errors.New(err)` 现在 `Code=System`，并支持 `Unwrap`；`errors.New(nil)` 不 panic。
- 字典 `Errors` 读写增加锁；并发修改请使用 `AddErrors` / `SetError`，读取快照用 `GetErrors`。
- `ParseErrors` 修复省略值/iota/非 const 声明导致的 panic 或覆盖；新增 `ParseErrorsE` 返回 error；生成文件对消息做转义并原子写。
- `WriteErrorsToMD` 转义 `|` 与换行。
- 若业务代码直接读取 `errors.Errors` map，仍可工作，但并发写不安全。

## 8. util / curl / captcha

- util 修复了多处 panic 与语义错误（详见 [util-curl-captcha.md](util-curl-captcha.md)），其中可能影响现有行为的变化：
  - `Strstr` 返回值修正为从 needle 起始处开始（旧版本错位少一个字节）。
  - `Rawurldecode` 不再把 `+` 转成空格。
  - `IsMobile` 严格为 11 位大陆手机号；`IsIPV4` 拒绝非纯 IPv4 字符串。
  - `Round` 对负数的 .5 按远离零方向取整（旧版本 `Floor(x+0.5)` 对 -1.5 得 -1）。
  - `Strtotime` 用本地时区解析（旧版本 UTC）；与 `Date` 保持一致。
  - `ArrayReverse` 返回新切片，不修改入参；`Putenv` 非法输入返回 error。
  - `GetJWT` 的 `jti` 改为 crypto/rand 生成，格式仍以 `tk` 开头；若旧系统依赖 `jti` 可预测/时间顺序，需要调整。
  - `VerifyJWT` 在 `exp == now` 时即视为过期。
  - `LoadPrivateKey` 支持 PKCS1 和 PKCS8；错误信息不再泄露私钥内容。
  - `IsCertValid` 起止时间改为闭区间。
  - `DecryptJWT` 先验签后解码；非法 header 类型返回 error 不 panic。
- `curl`：
  - `Opts.Retry` 现在表示重试次数（总尝试次数 = Retry+1；旧版本实际总尝试次数 = Retry），且每次 `Do` 重置 `Tried`。
  - 支持 PATCH/HEAD/OPTIONS 等任意方法；不支持的数据类型返回 error 不 panic。
  - `BindResponse` 仅接受 2xx、限制 32MiB，对错误状态返回 error（旧版本可能尝试解析错误体）。
- `captcha`：
  - `InitCaptcha(fontFile)` 返回 `error`；未初始化调用 `GetCaptchaE` 返回 error；推荐使用新函数 `GetCaptchaE`。
  - 答案使用 crypto/rand 生成，`Captcha.Code` 的 JSON tag 为 `-`（不再随 JSON 输出，防止答案泄露给前端）；如现有前端曾直接读取响应里的 `code` 字段，需要改为仅使用 `captcha_id` 与 `image`，答案由服务端保存校验。
  - 同一进程内串行化验证码生成，保证并发安全。
