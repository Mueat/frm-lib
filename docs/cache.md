# cache（Redis）

基于 `github.com/redis/go-redis/v9`。包级连接池表 `pools` 由 `sync.RWMutex` 保护，**不做实例化对象**。

## RedisConfig

| 字段 | 说明 | 默认值 |
|---|---|---|
| `Network` | `tcp` 或 `unix` | `tcp` |
| `Addr` | 地址 `host:port` | 必填 |
| `Username` | Redis 6+ ACL 用户名 | 空 |
| `Password` | 密码 | 空 |
| `Prefix` | key 前缀 | 空 |
| `DB` | 数据库序号 | 0 |
| `PoolSize` | 最大连接数 | go-redis 默认 |
| `MinIdleConns` | 最小空闲连接数 | go-redis 默认 |
| `IdleTimeout` | 空闲连接超时（秒），映射为 `ConnMaxIdleTime` | go-redis 默认 |
| `Default` | 是否默认连接 | false |
| `QueryCacheTTL` | `Query`/`SaveQuery` 缓存过期秒数 | 3600 |

## 生命周期

```go
func InitRedis(configs map[string]RedisConfig) error
func CloseRedis() error
func GetRedis(name string) *Pools      // name=="" 返回 Default；显式名称不存在返回 nil
func GetDefaultRedis() *Pools
```

- `InitRedis` 可重复调用：逐个 `NewClient` 并 `Ping`（5 秒超时），全部成功后加锁替换旧连接池并关闭旧客户端；任一失败返回 `error` 并保留旧连接池。
- `GetRedis("typo")` 对不存在的显式名称返回 `nil`，**不会静默回退到默认连接**；使用前必须判空。
- `CloseRedis` 关闭并清空全部连接池，可重复调用。
- `Pools` 提供 `GetClient() *redis.Client`、`GetKey(key) string`、`Pipeline()` 以及常用命令封装。

## 常用方法

```go
Set(k, v string, ex time.Duration) error
SetNXEX(k, v string, ex time.Duration) (bool, error)
GetString(k string) string                 // 不存在或错误时返回 ""
Del(k string) error
Expire(k string, ex time.Duration) error
Exists(k string) (bool, error)
LPush(k string, v string) error
BatchPushQueue(k string, values []string) error
PopQueue(k string, timeout time.Duration) (string, error)
HGet(key, field string) (string, error)
HGetAll(k string) (map[string]string, error)
HSet(key, field, value string) error
HMSet(key string, values map[string]interface{}) error
HDel(key string, fields []string) error
HLen(key string) (int64, error)
SMembers(key string) ([]string, error)
ZAdd(key string, score int64, member interface{}) error // go-redis v9 传 redis.Z 值
ZRangeAll(key string) ([]string, error)
ZRem(key string, members []string) error
ZCard(key string) (int64, error)
Incr(key string) (int64, error)
Decr(key string) (int64, error)
SetBit/GetBit/BitCount/BitOpAnd/BitOpOr/BitOpXor/BitOpNot/BitPos
```

- 所有 key 都会自动拼接 `Prefix`。
- 方法内部使用 `context.Background()`；暂无 `WithContext` 变体。
- 日志已脱敏：不再记录 value、队列值等敏感内容，仅记录 key 与错误。

## Query / SaveQuery 缓存

```go
func (r *Pools) Query(key string, data interface{}, fields ...interface{}) error
func (r *Pools) SaveQuery(key string, data interface{}, fields ...interface{}) error
```

- 本质是 Redis Hash：`key` 为 hash key，`fields` 值序列化后作为 hash field；`data` 为 JSON。
- **旧版本 `queryField` 实际未包含字段值，导致相同参数个数不同参数值互相串缓存；现已修复**：field 为各字段值用 `\x1f` 连接后再 Base64URL 编码，不再与旧缓存兼容（旧缓存自然过期即可）。
- 缓存不存在返回 `ErrCacheNotFound`（`errors.Is(err, cache.ErrCacheNotFound)`，消息为 `"CacheNotFound"`）；缓存内容不是合法 JSON 时返回解码错误，不再静默当作成功。
- `SaveQuery` 写入字段后会为整个 hash 刷新过期时间：`RedisConfig.QueryCacheTTL` 秒，`<=0` 时默认 **3600 秒**（旧版本永不TTL，会无限增长）。
- 注意 TTL 对整个 hash 生效：每次 `SaveQuery` 都会续期整个 hash 的所有字段。

示例：

```go
rdb := cache.GetRedis("main")
if rdb == nil {
	return errors.New("redis not initialized")
}
var user User
err := rdb.Query("user", &user, userID)
if errors.Is(err, cache.ErrCacheNotFound) {
	// 查库
	_ = rdb.SaveQuery("user", user, userID)
} else if err != nil {
	// 缓存反序列化失败等
}
```

## 测试

`cache/redis_test.go` 使用 `github.com/alicebob/miniredis/v2` 覆盖初始化/重连失败回滚、前缀、基本命令、查询缓存命中/未命中/损坏/字段隔离与 TTL，无需真实 Redis。
