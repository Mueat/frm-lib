# log

基于 zerolog 的全局日志管理器。包级变量由 `sync.RWMutex` 保护，**不做实例化对象**。

## LogConfig

| 字段 | 说明 | 默认值 |
|---|---|---|
| `LogPath` | 日志目录 | 当前目录（空） |
| `LogName` | 日志文件名；可包含 strftime 时间格式（如 `app.%Y%m%d.log`） | 必填，否则 `Init` 返回错误 |
| `LogLevel` | zerolog 级别：-1 Trace、0 Debug、1 Info、2 Warn、3 Error、4 Fatal、5 Panic | 0（Debug） |
| `AccessLogFormat` | HTTP 访问日志格式 JSON：`{"输出字段":"$内置字段"}`，仅被 `http.GinServer.SetLogger` 使用 | 空（输出全部字段） |
| `Default` | 是否默认日志 | false |
| `RotationTime` | 轮转周期（秒） | 86400 |
| `MaxAge` | 日志保留时长（秒）；与 RotationCount 同时设置时 RotationCount 优先 | 7×86400 |
| `RotationCount` | 保留最近 N 个日志文件；>0 生效（此时不再使用 MaxAge） | 0 |
| `AccessLogBody` | 访问日志是否记录原始请求体（可能包含密码/token），默认关闭 | false |

## 文件命名与轮转

- `LogName` 含 `%`：按 strftime 模式生成文件名，例如 `LogName="app.%Y%m%d.log"` 生成 `logs/app.20261229.log`。
- `LogName` 不含 `%`：实际写入文件为 `LogName.YYYYMMDDHHMMSS`（如 `logs/app.log.20261229183709`），避免旧版本“永不轮转”的问题。
- 使用 `github.com/lestrrat-go/file-rotatelogs v2.4.0` 实现轮转与清理；目录不存在会自动创建（0755）。

## 函数

```go
func Init(confs map[string]LogConfig) error // 可重复调用；全部成功才替换并关闭旧文件；失败保留旧配置
func Close() error                         // 关闭全部文件句柄并清空配置，可重复调用
func Has(name string) bool
func Get(name string) *zerolog.Logger      // name=="" 返回 Default 日志；显式名称不存在返回写 stderr 的兜底 logger
func GetConfig(name string) *LogConfig     // 返回配置副本指针；不存在返回 nil
func GetConfigs() map[string]LogConfig     // 返回配置副本
func Hook(name string, hook zerolog.Hook, all bool) // 给指定日志（all=true 时全部）添加 Hook，修复旧版本赋值丢失问题
func Debug() *zerolog.Event
func Info() *zerolog.Event
func Warn() *zerolog.Event
func Error() *zerolog.Event
func Fatal() *zerolog.Event // 注意：zerolog Fatal 会 os.Exit(1)
func Panic() *zerolog.Event
```

## 示例

```go
if err := log.Init(map[string]log.LogConfig{
	"main": {
		LogPath:      "logs",
		LogName:      "app.log",
		LogLevel:     1,
		Default:      true,
		RotationTime: 24 * 3600,
		MaxAge:       7 * 24 * 3600,
	},
}); err != nil {
	panic(err)
}
defer log.Close()

log.Info().Str("module", "user").Msg("server started")
log.Error().Err(err).Msg("query failed")

// Hook 示例
log.Hook("main", myHook, false)
```

## 注意

- `Init` 返回 `error`（旧调用忽略返回值仍可编译，但建议处理错误）。
- `Get(name)` 对显式不存在的名称不再静默回退到默认日志，而是返回 stderr 兜底 logger；`name == ""` 才使用 `Default`。
- 日志内容脱敏：Redis/HTTP 等库内部已不再打印密码、token、请求体等敏感值；业务日志请自行避免输出敏感字段。
- `Close()` 后 `Has(name)` 为 false，`Get(name)` 返回 stderr 兜底 logger；再次 `Init` 可重新启用文件日志。
