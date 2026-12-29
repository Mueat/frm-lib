# http（Gin 封装）

基于 `github.com/gin-gonic/gin v1.13.0`。包级 `config` 由 `sync.RWMutex` 保护，**不做实例化对象**。

## ServerConfig

| 字段 | 说明 | 默认值 |
|---|---|---|
| `Name` | 服务名 | - |
| `Environment` | `DEVELOPMENT`/`PRODUCTION`/`UAT`/`TESTING`/`CRASH` | 非 DEVELOPMENT 时 Gin 使用 ReleaseMode |
| `URL` | 域名地址（仅透传保存） | - |
| `ApiURLPrefix` | 接口前缀，如 `/api` | 空 |
| `TimeZone` | 时区（仅透传保存） | - |
| `ListenAddr` | 监听地址，如 `:8080` | - |
| `TrustedProxies` | 可信代理 IP 或 CIDR 列表，如 `["10.0.0.0/8","127.0.0.1"]`；**为空表示不信任任何代理头** | nil |
| `ReadHeaderTimeout` | 读取请求头超时（秒） | 5 |
| `ReadTimeout` | 读超时（秒） | 30 |
| `WriteTimeout` | 写超时（秒） | 60 |
| `IdleTimeout` | 空闲连接超时（秒） | 120 |
| `ShutdownTimeout` | 优雅关闭等待时间（秒） | 10 |
| `MaxBodyBytes` | JSON 请求体最大字节数 | 8 MiB（8388608） |

## 初始化与路由

```go
server := http.Init(conf.Server) // 返回 *GinServer{Engine: *gin.Engine}
server.SetLogger("access")        // 必须在注册路由之前调用！
server.Use(mw1, mw2)             // 必须在注册路由之前调用（Gin 语义）
server.Get("/users", handler)
server.Post("/users", handler)
server.Handle(http.MethodPatch, "/users/:id", handler)
server.Group("/admin", []http.Router{
	{Method: http.MethodGet, URL: "/list", Handler: listHandler},
}, authMiddleware, auditMiddleware)
server.Static("/static", "./static")
server.LoadHTMLGlob("templates/*")
if err := server.Start(); err != nil { ... }
```

- `Handler` 类型：`func(app *http.App)`；`Router` 结构：`{Method, URL, Handler}`；`MergeRouters` 合并路由表。
- **路由前缀**：`Handle`/`Get`/`Post` 会自动拼接 `ApiURLPrefix`，`Group` 也会给 `groupURL` 拼接前缀。拼接规则：去掉前缀尾部 `/`、保证以 `/` 开头、路径以 `/` 开头，因此 `prefix="api/"` + `url="health"` → `/api/health`，不会出现 `/apiusers` 或 `//`。
- **中间件顺序**：`Init` 先注册 panic Recover、NoRoute、请求体解析中间件，之后按注册顺序执行 `SetLogger`、`Use`、`Group` 中间件与 handler。`Use`/`Group` 支持同时传多个中间件（已修复旧版本循环变量捕获导致只有最后一个生效的问题）。
- **重要**：Gin 的 `Use` 只影响调用之后注册的路由；请始终先 `SetLogger`/`Use` 再注册路由。

## App（handler 上下文）

`func InitApp(c *gin.Context) App` 包装了 `Request` 与 `Response`。

### 请求

| 方法 | 说明 |
|---|---|
| `GetBody() []byte` | 原始 JSON 请求体；未经过中间件或非 JSON 时返回 `nil`，不 panic |
| `Bind(v) error` | `json.Unmarshal(GetBody(), v)`；失败仅记录错误类型，不记录请求体 |
| `GetBodyStr(k)` / `GetBodyInt64(k)` / `GetBodyBool(k)` | 读取 JSON 顶层的 string/int64/bool；int64 支持 float64、`json.Number`、数字字符串并检查范围 |
| `BodyBind(k, v)` | 把顶层某个 key 的 JSON 再解码到 v；key 不存在返回 `ErrBodyKeyNotFound` |
| `GetBodyStrSlice` / `GetBodyInt64Slice` | 解析失败返回 nil |
| `GetQuery(key, def)` / `GetQueryInt64(key, def)` / `BindQuery(v)` | query 参数（int64 用 `ParseInt(...,64)`） |
| `GetParam(key)` | 路径参数 |
| `GetForm(key, def)` | POST form 值 |
| `GetFile(field)` | 上传文件 |
| `GetHeader` / `GetUserAgent` | 请求头 / UA |
| `GetIP()` | 客户端 IP，规则见下 |
| `Set/Get/GetString/...` | 透传 gin.Context 的键值读取 |

**请求体读取规则**（由 `Init` 注册的中间件完成）：

- 仅对 `Content-Type` 包含 `application/json` 的 **POST / PUT / DELETE / PATCH** 读取并缓存请求体；其他方法/类型得到空 `[]byte{}`。
- 最大 `MaxBodyBytes`（默认 8 MiB）；超出返回 HTTP **413** 和 `{"code":2,"msg":"request body too large","data":null}` 并中止后续处理。
- 读取后会重新设置 `c.Request.Body`，handler 中自行读取 body 仍可用。

### 客户端 IP 与代理头

- `Request.GetIP()` 不再直接信任任意 `X-Real-IP`/`X-Forwarded-For`。
- 仅当直连 `RemoteAddr` 命中 `ServerConfig.TrustedProxies`（IP 或 CIDR）时，才从 `X-Forwarded-For` 从右向左取第一个不可信地址；否则使用 `X-Real-IP`（若合法）或直连地址。
- 访问日志的 `$client_ip` 使用同一套逻辑。
- 部署在 Nginx/负载均衡后时，**必须**配置 `TrustedProxies`，否则拿到的客户端 IP 是代理 IP。

### 响应

```go
type ApiResponse struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}
```

| 方法 | 说明 |
|---|---|
| `Success(v)` | `{"code":0,"msg":"success","data":v}` |
| `Error(code, msg)` | 业务错误响应 |
| `App.Error(code)` | 文案取自 `errors.GetErrorMsg(code)`，未定义时为 `UnknownError` |
| `App.ErrorMsg(msg)` | `code=-1`、自定义文案（兼容旧行为） |
| `Resp(v, err *errors.Err)` | `err == nil` 成功；非 nil 始终按错误返回（`Code==0` 用 `System`，`Msg` 为空取字典） |
| `Status(code) *App` | 设置 HTTP 状态码（`App.Status` 会传递到响应）；默认 200 |
| `Json(v)` / `Send(str)` / `HTML(name, obj)` | 直接输出 |
| `Abort()` / `AbortWithStatus(code)` | 中止后续 handler |

- panic 由 Recover 中间件捕获：使用 zerolog 记录 panic 值与堆栈，返回 HTTP 200 + `{"code":500,...}`（沿用旧业务约定）。
- 未匹配路由 `NoRoute` 返回 HTTP 200 + `{"code":404,...}`。
- `Resp(nil, errors.New(stdErr))` 现在返回业务错误（旧版本 `Code=System` 也可能因 `errors.New` 未设 Code 被当成成功，已修复）。

## 访问日志 SetLogger

```go
server.SetLogger("access")
```

- 日志名称必须已在 `log.Init` 中配置；未配置时记录一条错误并返回（不注册中间件）。
- 访问日志默认字段：`$client_ip`、`$timestamp`、`$timestamp_unix`、`$server_addr`、`$method`、`$body_size`（响应体字节数）、`$request_time`、`$http_host`、`$http_user_agent`、`$status`、`$http_referer`、`$request_uri`、`$args`、`$http_x_forwarded_for`、`$error`、`$body`（仅 `AccessLogBody=true` 时）。
- `AccessLogFormat` 为 JSON 映射 `{"输出字段名":"$内置字段"}`；解析成功时**只输出映射中的字段**；JSON 非法时记录错误并退回输出全部字段。
- 请求体可能包含密码、token，默认 **不记录**；确需排查时再设置 `AccessLogBody=true`。
- 服务器 IP 在 `SetLogger` 时取一次并缓存（`util.GetServerIP` 已加锁且失败返回空串）。

## 优雅关闭 Start

```go
func (s *GinServer) Start() error
```

- 使用标准库 `net/http.Server`（已移除归档的 `facebookgo/grace`）。
- 自动配置上表超时与 `MaxHeaderBytes = 1 MiB`。
- 监听 `os.Interrupt` 与 `syscall.SIGTERM`；收到信号后调用 `srv.Shutdown(ctx)`（超时 `ShutdownTimeout` 默认 10 秒），超时则强制 `Close()` 并返回错误。
- 监听失败（如端口占用）会通过返回值报告。
- 阻塞直到退出；测试中可直接使用 `server.Engine.ServeHTTP(recorder, req)`，无需调用 `Start`。

## 环境判断

```go
IsDevelopment() / IsTesting() / IsProduction() / IsUat() / IsCrash()
IsProdcution() // 兼容旧拼写，等价于 IsProduction，建议改用 IsProduction
```

## 测试

`http/server_test.go` 使用 `httptest` 覆盖：中间件顺序（Use/Group 多中间件）、前缀拼接、PATCH 请求体、代理头信任与不信任、Resp 错误语义、413 限制、GetBody 安全、访问日志自定义格式与请求体脱敏。
