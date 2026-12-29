# config

解析 TOML 配置文件到任意结构体。

```go
func ParseConfig(filePath string, v interface{}) error
```

- 底层使用 `github.com/BurntSushi/toml` 的 `DecodeFile`。
- 字段名默认按 Go 结构体字段名匹配（不区分大小写）；可在结构体上加 `toml:"..."` tag。
- 失败时返回 `*errors.Err`（`Code = errors.System(1)`，`Msg` 为底层错误文本），支持 `errors.Unwrap` 取原始错误。

示例：

```go
type Config struct {
	AppName string
	Basic   BasicConfig
	Log     map[string]log.LogConfig
	Mysql   map[string]db.MysqlConfig
	Redis   map[string]cache.RedisConfig
}

conf := Config{}
if err := config.ParseConfig("./config.toml", &conf); err != nil {
	log.Error().Err(err).Msg("load config failed")
}
```

注意：

- 配置中的密码等敏感信息不要写日志；`config.ParseConfig` 本身不会输出配置内容。
- 各包的 `Init` / `ConnectMysql` / `InitRedis` 会校验自己的配置并返回 `error`（如 MySQL `Host`/`Username`/`DBName` 为空、Redis `Addr` 为空、日志 `LogName` 为空等）。
