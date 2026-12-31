---
name: frm-lib
description: 在编写、修改或审查使用 github.com/Mueat/frm-lib 的 Go 服务端代码时加载。提供该库的包选择、初始化/关闭顺序、全局变量+RWMutex 约定、MySQL/GORM 自定义类型/QueryDate/Paginate、Redis v9、Gin HTTP 封装、访问日志脱敏、错误码、日志轮转、JWT/AES/PEM/captcha 的正确用法、已移除模块（SQLite/LDAP/微信）与常见陷阱。
---

# frm-lib 使用指南（给 AI 的 Skill）

`github.com/Mueat/frm-lib` 是内部 Go 服务端基础库：Gin v1.13 + GORM v1.31 + go-redis v9 + zerolog，**仅支持 MySQL**。使用前先读仓库 `docs/` 对应章节；本 Skill 是必须遵守的速查与红线。

## 0. Orbit 工作台 Git 工作流（必须遵守，最新规则）

在 Orbit 工作台项目中处理任何会修改文件的任务时：

1. 先创建/确认任务，取得任务 id（`task-YYMMXXXX`）。
2. 每次修改（包括同一任务的后续轮次）先切到 `dev`：`git switch dev`；**若 `dev` 配置了上游，先 `git pull --ff-only` 拉取到最新**（当前 frm-lib 的 dev 未配置上游则直接使用本地最新 dev），然后直接修改与提交。
3. **直接在最新 `dev` 上修改、提交，不再创建任务分支**：不要从 `dev` 拉出 `dev-YYMMXXXX`，也不要另建临时开发分支；**严禁直接修改 `main`/`master`/`uat`**。旧规则中“每次从 dev 拉 dev-YYMMXXXX 任务分支再合并回 dev”已废止。
4. 提交标题必须为 `#YYMMXXXX <feat|fix|refactor|docs|test|chore> 具体描述`（中文用户/中文客户端用中文描述），并写详细提交说明 body（解决什么问题、改了哪些文件/模块、方案、影响、验证）；同一任务多次提交共用同一 `#YYMMXXXX` 前缀。
5. 提交后读取真实 `git rev-parse HEAD` / 提交 message / 变更文件统计，用 `workbench_update_task` 的 `gitCommits` 写回关联；AI 完成实现验证后任务状态只能设「待验收」，只有用户本轮明确验收并传 `userConfirmedComplete:true` 才可设「已完成」。
6. 未经用户明确要求或发布授权，不自动合并/推送到 `uat`/`main`/`master`，不强推、不重写历史；工作区有未提交的用户改动或冲突时先保留现场并说明，不覆盖用户改动。
7. 缺少 `dev`/`uat` 分支时，按最新 `orbit-project-data` Skill 从最新主分支创建；一切以最新 `orbit-project-data` Skill 为准。

## 1. 红线（MUST / MUST NOT）

- **MUST** 遵循第 0 节的 Orbit Git 工作流：在最新 `dev` 上直接修改并提交，不创建 `dev-YYMMXXXX` 或其他任务/临时分支。
- **MUST NOT** 使用或建议已删除的模块：`db/sqlite.go`（`SqliteConfig`、`ConnectSqlite`、`GetSqlite`）、`util/ldap.go`（`LdapLogin`、`LdapConfig` 等）、整个 `weixin` 包。它们及其依赖（gorm sqlite 驱动、go-ldap、wechatpay-go）已被移除；需要这些能力时在业务项目用其他方式实现。
- **MUST NOT** 把库内全局注册表改造成实例化对象/单例 struct。项目明确要求保留**包级变量 + `sync.RWMutex` + 明确的 `Init`/`Close`**：HTTP `config`、Redis `pools`、`loggers`/`configs`、`Errors`、验证码 `cap`、MySQL 连接表都通过包函数访问。
- **MUST** 检查 `Init*`/`Connect*`/`Close*` 返回的 `error`；**MUST** 对 `GetMySql`/`GetRedis` 判空（显式名称不存在返回 `nil`，不静默回退 Default；只有名称 `""` 才取 `Default=true`）。
- **MUST** 在进程退出路径调用 `log.Close()`、`db.CloseMysql()`、`cache.CloseRedis()`；`GinServer.Start()` 自行处理信号优雅关闭。
- **MUST NOT** 输出或记录明文密码、私钥、token、请求体中的敏感字段。库已做脱敏：HTTP 访问日志默认不记录 `$body`，`Bind` 错误不打印 body，Redis 日志不打印 value，PEM 错误不包含私钥原文。不要把这些加回去。
- **MUST** 把 `log.Init`、`http.Init`、`db.ConnectMysql`、`cache.InitRedis`、`captcha.InitCaptcha` 当作可重复调用且失败保留旧资源的操作；不要在库外另写包级状态绕过它们。
- 依赖/Go 版本：`go 1.26.0`，Redis 客户端 import 必须是 `github.com/redis/go-redis/v9`（不是 v8）。

## 2. 初始化与关闭顺序（模板）

```go
var conf Config // Log map[string]log.LogConfig; Mysql map[string]db.MysqlConfig; Redis map[string]cache.RedisConfig; Server http.ServerConfig
if err := config.ParseConfig("./config.toml", &conf); err != nil { return err }

if err := log.Init(conf.Log); err != nil { return err }
defer log.Close()

if err := db.ConnectMysql(conf.Mysql); err != nil { return err }
defer db.CloseMysql()

if err := cache.InitRedis(conf.Redis); err != nil { return err } // 不用 Redis 可省略
defer cache.CloseRedis()

server := http.Init(conf.Server)
server.SetLogger("access") // 必须在 Use/路由注册之前
server.Use(authMiddleware) // 多个中间件按参数顺序全部执行
server.Get("/ping", func(a *http.App) { a.Success("pong") })
if err := server.Start(); err != nil { log.Error().Err(err).Msg("server exit") }
```

## 3. 各包正确用法

### db（MySQL / GORM）

- `db.ConnectMysql(map[string]db.MysqlConfig)` → `error`；失败保留旧连接。默认值：`Charset=utf8mb4`、`Location=Local`、`MaxOpen=100`、`MaxIdle=10`、`ConnMaxLifetime=3600s`、`SlowThreshold=200ms`、`LogLevel=Warn(3)`、连接/读/写超时 `5s/30s/30s`、`InterpolateParams=false`。`Password` 可含特殊字符（内部用驱动 Config/Connector）。
- `MysqlConfig.InterpolateParams`（TOML 可写 `interpolateParams = true/false`，key 大小写不敏感）会透传到 go-sql-driver 的 `mysql.Config.InterpolateParams`；设为 true 由驱动在客户端插值 SQL 占位符（减少预编译往返），但不兼容 `multiStatements` 及部分不安全 collation，默认 false。
- `db.GetMySql(name)`：`name==""` 取默认；显式不存在返回 `nil`。`db.GetMysqlConfigs()` 返回副本。新增 `db.IsMysqlConnected`、`db.CloseMysql`。
- `db.QueryDate(tx, "created_at", "date,2026-12-01,2026-12-31")`：闭区间，也可 `quarter,1,4`（仅 MySQL）；`fieldName` 只能是 `column` 或 `table.column` 合法标识符（自动反引号）；空 query 原样返回；**解析失败/非法列名/未知类型会写入返回 `*gorm.DB.Error`，使用前必须检查 `tx.Error`**。
- **分页优先使用泛型 `db.PaginateG[User](tx, page, perPage)`**：返回 `*db.PageResult[User]`，`Data` 为 `[]User` 强类型（空结果/越界为 `[]` 而不是 `null`）。旧 `db.Paginate(tx, &list, page, perPage)` 仍保留但已标记 Deprecated，`Pagination.Data` 仍是 `interface{}`；`Pagination.PrePage` / JSON `pre_page` 为兼容保留，不要擅自改名。
- 分页细节：`args` 可省略（默认 1/20）；`perPage` 上限 `db.MaxPaginatePerPage=1000`；`db==nil` 返回 error；不自动 Order，调用方自己 `Order`。**总数统一按 `COUNT(*)` 统计，忽略调用方 `Select` 的查询列**（GORM 原生 Count 对单列 Select 会 `COUNT(col)` 漏掉 NULL 行），而 Find 仍只返回 `Select` 指定的列；`Distinct` / `Select("DISTINCT ...")` / `GROUP BY` 查询用子查询按去重/分组后的结果集统计；调用方已有的 `Limit/Offset` 会先清除再由分页参数覆盖（仍建议传干净查询）。
- 泛型审查结论：只有分页这类“返回集合固定”的 API 真正需要泛型；HTTP `Success/Resp`、`Bind*`、`App.Set/Get`、`cache.Query`、`util.Array*`/`Ternary`/`InArray`、`config.ParseConfig`、`curl.BindResponse` 等因动态 JSON、目标指针、异质值或兼容性原因**不要擅自改成泛型**（完整结论见 `docs/development.md`）。
- 自定义类型（全部实现了 SQL/JSON 编解码）：
  - `DataTypeJson{RawMessage}`：空值→SQL NULL/JSON `null`；非空必须是合法 JSON，否则 `Value`/`Scan`/`Unmarshal` 返回 error；`UnmarshalTo(v)`；`GormDataType()=="string"`（MySQL 文本列）。
  - `DataTypeNumbers{V []int64}`：空切片→NULL/null；`Value` 写 `1,2,3`；`Scan` 兼容逗号串与 JSON 数组 `[1,2,3]`，非法元素返回 error；JSON 输出数组。
  - `DataTypeDate{*time.Time}`：JSON `"YYYY-MM-DD"`，GORM 类型 `date`；`DataTypeDateStamp{*time.Time}`：JSON `"YYYY-MM-DD HH:MM:SS"`，GORM 类型 `timestamp`；`Scan` 接受 `time.Time`/字符串（`YYYY-MM-DD`、`YYYY-MM-DD HH:MM:SS`、RFC3339 等）；`UnmarshalJSON` 支持 `null`/`""`/合法时间，非法返回 error。使用前判 `IsNil()`。
- 业务 SQL 迁移文件若由你新增，按工作台规范登记到任务 `relatedMigrations`。

### cache（Redis / go-redis v9）

- `cache.InitRedis(map[string]cache.RedisConfig) error`（会 Ping，5s 超时；可重复调用/失败回滚）、`cache.CloseRedis()`、`cache.GetRedis(name)`（`""` 取 Default；显式未命中返回 `nil`）。
- `RedisConfig`：`Network` 默认 tcp、`Addr` 必填、`Prefix` 自动拼 key、`QueryCacheTTL` 秒（默认 3600）、`IdleTimeout` 秒（映射 `ConnMaxIdleTime`）。
- `Pools` 方法：`Set/SetNXEX/GetString/Del/Expire/Exists/LPush/BatchPushQueue/PopQueue/HGet/HGetAll/HSet/HMSet/HDel/HLen/SMembers/ZAdd/ZRangeAll/ZRem/ZCard/Incr/Decr/Bit*/Pipeline/GetClient/GetKey`。`ZAdd` 在 v9 使用 `redis.Z` 值（库已封装，直接调用 `Pools.ZAdd(key, score, member)` 即可）；需要原生客户端时 `GetClient()` 返回 `*redis.Client`（v9）。
- `Query(key, &dst, fields...)`：未命中返回 `cache.ErrCacheNotFound`（用标准库 `errors.Is` 判断）；缓存 JSON 损坏返回解码错误。`SaveQuery(key, data, fields...)` 写 hash 并刷新整个 hash 的 TTL（默认 3600s）。新 field 编码含字段值（旧版本不同字段值会串缓存，且与旧缓存键不兼容）。
- 库方法内部使用 `context.Background()`，目前没有 `WithContext` 变体；需要取消/超时时直接使用 `GetClient()`。

### http（Gin 封装）

- `http.Init(conf)` → `*GinServer{Engine}`；`conf` 字段：`Environment`（非 DEVELOPMENT 用 ReleaseMode）、`ListenAddr`、`ApiURLPrefix`、`TrustedProxies []string`、`ReadHeaderTimeout/ReadTimeout/WriteTimeout/IdleTimeout/ShutdownTimeout`（秒）、`MaxBodyBytes`（默认 8MiB）。
- 路由：`Get/Post/Handle(method,url,handlers...)` 自动拼 `ApiURLPrefix`；`Group(groupURL, []Router{{Method,URL,Handler}}, middlewares...)` 同样拼前缀；斜杠安全（`prefix="api/"`+`url="health"`→`/api/health`）。`Use`/`SetLogger` **必须在注册路由之前调用**（Gin 语义）。
- 请求体：只对 JSON 的 `POST/PUT/DELETE/PATCH` 读取并缓存；超过 `MaxBodyBytes` 返回 HTTP 413 `{"code":2,"msg":"request body too large","data":null}`；`a.GetBody()` 安全返回 nil；`a.GetBodyInt64` 支持数值/`json.Number`/数字字符串；`a.BodyBind` 缺 key 返回 `http.ErrBodyKeyNotFound`。
- 客户端 IP：默认**不信任**任何 `X-Forwarded-For`/`X-Real-IP`；仅当直连 `RemoteAddr` 命中 `conf.TrustedProxies`（IP/CIDR）时才解析。部署在代理后必须配置，否则拿到代理 IP（影响 JWT IP 校验/限流/审计）。
- 响应：`a.Success(data)`→`{"code":0,"msg":"success","data":...}`；`a.Error(code)`；`a.ErrorMsg(msg)`（code=-1）；`a.Resp(data, *errors.Err)`（非 nil 错误一律按错误返回，Code==0 用 System）；`a.Status(code)` 可设 HTTP 状态码。业务失败/404/panic 仍返回 HTTP 200 + 业务 code（500 panic 由 Recover 捕获并记录堆栈）；只有 413 等传输层错误改 HTTP 状态。
- 中间件签名 `func(*http.App)`；`App` 还提供 `DefaultDB()/DB(name)`、`DefaultRedis()/Redis(name)`、`Log(name)/LogInfo()...`、`GetIP()/GetHeader()/GetUserAgent()`、`GetQuery/GetQueryInt64/BindQuery/GetParam/GetForm/GetFile`、`Set/Get/GetString...`、`Next/Abort/AbortWithStatus`。
- 访问日志 `server.SetLogger("access")` 必须在 log.Init 中配置同名日志；字段 `$client_ip,$timestamp,$timestamp_unix,$server_addr,$method,$body_size,$request_time,$http_host,$http_user_agent,$status,$http_referer,$request_uri,$args,$http_x_forwarded_for,$error`，`$body` 仅当 `LogConfig.AccessLogBody=true` 时输出（默认 false）。`AccessLogFormat` 是 `{"输出字段":"$内置字段"}` JSON，非法 JSON 时记录错误并退回输出全部字段。
- `GinServer.Start()` 基于标准库 http.Server，带超时；收到 `os.Interrupt`/`SIGTERM` 后 `Shutdown(ShutdownTimeout)`，阻塞直到退出并返回错误。已移除 `facebookgo/grace`。测试可直接用 `server.Engine.ServeHTTP`。

### log

- `log.Init(map[string]log.LogConfig) error`（可重复调用/失败保留旧日志）；`log.Close()`；`log.Get(name)`：`""` 取 Default，显式不存在返回 stderr 兜底 logger；`Has/GetConfig/GetConfigs/Hook/Debug/Info/Warn/Error/Fatal/Panic`。
- `LogConfig`：`LogPath`、`LogName`（必填，可含 strftime `%` 格式）、`LogLevel`（zerolog：-1 Trace,0 Debug,1 Info,2 Warn,3 Error,4 Fatal,5 Panic）、`Default`、`RotationTime`（秒，默认 86400）、`MaxAge`（秒，默认 7 天；与 RotationCount 同时设置时 RotationCount 优先）、`RotationCount`、`AccessLogFormat`、`AccessLogBody`（默认 false）。
- 文件名不含 `%` 时实际写入 `LogName.YYYYMMDDHHMMSS`（真正轮转）；需要固定文件名模式请使用 `%` 格式；目录自动创建。使用 `lestrrat-go/file-rotatelogs` v2.4.0。
- `Hook` 现在赋值生效；`Fatal` 会 `os.Exit`，库/业务谨慎使用。

### errors

- 本包与标准库同名，同时需要时取别名：`stdErrors "errors"`，`frmErrors "github.com/Mueat/frm-lib/errors"`。
- 常量：`OK=0, System=1, Params=2, ModelNotFound=3, Unauthorized=401, Forbidden=403, NotFound=404, InternalServerError=500`。
- `frmErrors.New(err)`：包装为 `*Err`，`Code=System`，支持标准库 `errors.Is/As/Unwrap`；`New(nil)` 不 panic。`frmErrors.Code(code)`、`frmErrors.Msg(msg)`。`Err` 含 `File/Func/Line/Code/Msg`，`Error()` 输出 JSON。`Resp` 对非 nil 错误永不当作成功。
- 字典并发安全：`AddErrors(map[int]string)`、`SetError(code,msg)`、`GetErrors()`（副本）、`GetErrorMsg(code)`（未定义返回 `UnknownError`）。不要直接并发写导出的 `Errors` map（仅为兼容保留）。
- 从 Go 常量生成字典用 `frmErrors.ParseErrorsE(src, dst, pkg) (map[int]string, error)`（文件/解析/写失败返回 error；`ParseErrors` 为兼容 panic 包装）；支持省略值重复上一表达式、iota、负数、括号、同文件已定义整数常量引用、整数算术/移位；只处理 const，不会被 import/type/var 覆盖 code 0；消息用 `strconv.Quote` 转义；`dst=""` 只解析不写文件。`WriteErrorsToMD(path)` 导出 Markdown（转义 `|` 和换行）。

### util / curl / captcha

- util 常用：`EncryptPassword/DecryptPassword`(bcrypt)、`Md5/Sha1/HMAC`、`EncryptJWT/DecryptJWT`、`GetJWT/VerifyJWT`、`AesEncrypt/AesDeCrypt/EnAesCode2Base64/DeAesCode2Base64`、`DecryptAES256GCM`、RSA OAEP/RSA 签名、`LoadCertificate/LoadPrivateKey/LoadPublicKey`（PKCS8+PKCS1；错误不泄露私钥）、`GetCertExpired/IsCertValid`、文件函数、`Strtotime/Date`（本地时区）、`IsMobile/IsEmail/IsURL/IsQQ/IsIPV4/IsIP`、`Strstr/Stripos/Nl2br/Rawurldecode/ParseStr/Substr`、`VersionCompare`、`Unpack`、`Array*`、`ParseRouterFile` 等。
- AES-CBC 仅加密不认证，新代码不要用它保护需要防篡改的数据；优先 `DecryptAES256GCM` 或自行 AEAD。`DecryptJWT` 先验签后解码、签名恒定时间比较、非法 header 返回 error；`GetJWT` 的 `jti` 为 crypto/rand；`VerifyJWT` 的 `exp <= now` 即过期，IP 必须完全一致。
- `curl.New(curl.Opts{ConnectTimeout, Timeout, UserAgent, Retry, ...})`：超时单位为秒；`Retry` 是**重试次数**（总尝试=Retry+1），每次 `Do` 重置 `Tried`，同 Client 并发调用会被串行化；支持 GET/POST/PUT/DELETE/PATCH/HEAD/OPTIONS；`Do` 对不支持的数据类型返回 error（不 panic）；`BindResponse(resp, &v)` 只接受 2xx、上限 32MiB，非 JSON 响应请直接读 `resp.Body`。
- `captcha.InitCaptcha(fontFile) error`（校验字体）；推荐 `captcha.GetCaptchaE(w,h) (Captcha,error)`（`GetCaptcha` 兼容，异常返回零值）；`Captcha.Code` 的 JSON tag 为 `-`，**答案绝不能返回给前端**，服务端保存 `ID->Code` 校验；答案与 ID 用 crypto/rand；全局实例有互斥锁。

## 4. 常见陷阱速查

| 陷阱 | 正确做法 |
|---|---|
| 误以为 `GetMySql("typo")` 会用默认库 | 显式名称不存在返回 nil；判空或修正名称 |
| `GetRedis("")` 没有 Default 配置 | 返回 nil；检查并配置 Default 或按名称获取 |
| 在代理后不配置 `TrustedProxies` | 客户端 IP 变成代理 IP；在 `ServerConfig` 配置可信 CIDR |
| 注册路由后才 `SetLogger`/`Use` | Gin 不会应用给已注册路由；必须先设置 |
| `QueryDate` 返回后不检查 `Error` | 非法日期/列名/quarter/类型都在 `tx.Error`，会导致后续查询失败或误用 |
| `Paginate` 后忘记 `Order` | 自己加 `Order`，并传未带 Limit/Offset 的查询 |
| 把旧版 Redis 缓存键/DataTypeJson 存成 NULL 的历史数据当正常 | 新行为与旧缓存/旧数据不兼容，清缓存并修复历史数据 |
| 直接把 `Captcha` JSON 化期待包含答案 | `Code` tag 为 `-`；用服务端存储校验 |
| 分页仍用 `Paginate(..., data interface{})` 或担心 `Select("name")` 让 Count 漏算 NULL | 改用 `PaginateG[T]`；Count 已固定 `COUNT(*)`，Distinct/GROUP BY 用子查询统计，Select 只影响返回列 |
| 又把 `log.Fatal`/`panic` 加回库函数 | 统一返回 error，由调用方处理 |
| 新增库级全局状态不加锁 | 包级变量必须 `sync.RWMutex` + `Init/Close`；不要改成实例化对象 |

## 5. 验证清单

- 改库代码：`go build ./...`、`go vet ./...`、`go test ./...`、`go test -race ./...` 必须通过；新增行为补单测。
- 改业务代码：至少编译依赖该库的包并跑相关测试；初始化顺序、错误处理、Close 调用完整。
- 改公开 API/默认值/行为：同步更新仓库 `docs/`、根 `README.md` 与本 Skill。
- 详细文档见仓库 `docs/README.md`（可从本文件 `../../docs/README.md` 定位）。
