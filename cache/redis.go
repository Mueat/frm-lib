package cache

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Mueat/frm-lib/log"
	"github.com/redis/go-redis/v9"
)

const defaultQueryCacheTTL = time.Hour

// ErrCacheNotFound 查询缓存不存在时返回。
var ErrCacheNotFound = errors.New("CacheNotFound")

var (
	ctx     = context.Background()
	poolsMu sync.RWMutex
	pools   map[string]*Pools
)

type Pools struct {
	Prefix string
	Config RedisConfig
	client *redis.Client
}

type RedisConfig struct {
	Network       string //连接类型 tcp or unix
	Addr          string //地址
	Username      string //用户名，redis6.0以上
	Password      string //密码
	Prefix        string //key的前缀
	DB            int64  //数据库
	PoolSize      int64  //最大链接数
	MinIdleConns  int64  //保持的最小链接数
	IdleTimeout   int64  //链接过期时间，单位：秒
	Default       bool   //是否是默认的redis
	QueryCacheTTL int64  // Query/SaveQuery 缓存的过期时间（秒），<=0 默认 3600 秒
}

// InitRedis 初始化 Redis 连接池。可重复调用：全部新连接 Ping 成功后原子替换旧连接并关闭旧连接；
// 任意连接失败时返回 error 并保留原有连接。
func InitRedis(configs map[string]RedisConfig) error {
	if len(configs) == 0 {
		return errors.New("cache: redis configs is empty")
	}
	newPools := make(map[string]*Pools, len(configs))
	for k, conf := range configs {
		if conf.Network == "" {
			conf.Network = "tcp"
		}
		if conf.Addr == "" {
			closePools(newPools)
			return fmt.Errorf("cache: redis %q addr is empty", k)
		}
		opts := &redis.Options{
			Network:         conf.Network,
			Addr:            conf.Addr,
			MinIdleConns:    int(conf.MinIdleConns),
			ConnMaxIdleTime: time.Duration(conf.IdleTimeout) * time.Second,
			PoolSize:        int(conf.PoolSize),
			DB:              int(conf.DB),
			Username:        conf.Username,
			Password:        conf.Password,
		}
		client := redis.NewClient(opts)
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := client.Ping(pingCtx).Err()
		cancel()
		if err != nil {
			_ = client.Close()
			closePools(newPools)
			return fmt.Errorf("cache: ping redis %q: %w", k, err)
		}
		newPools[k] = &Pools{
			client: client,
			Config: conf,
			Prefix: conf.Prefix,
		}
	}

	poolsMu.Lock()
	oldPools := pools
	pools = newPools
	poolsMu.Unlock()

	closePools(oldPools)
	return nil
}

func closePools(ps map[string]*Pools) error {
	var firstErr error
	for _, p := range ps {
		if p == nil || p.client == nil {
			continue
		}
		if err := p.client.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// CloseRedis 关闭并清空全部 Redis 连接池，可重复调用。
func CloseRedis() error {
	poolsMu.Lock()
	oldPools := pools
	pools = nil
	poolsMu.Unlock()
	return closePools(oldPools)
}

// GetRedis 按名称获取连接池；name 为空时返回 Default=true 的连接池。
// 显式指定了不存在的名称时返回 nil，不会静默回退到默认连接。
func GetRedis(name string) *Pools {
	poolsMu.RLock()
	defer poolsMu.RUnlock()
	if name != "" {
		return pools[name]
	}
	for _, pool := range pools {
		if pool != nil && pool.Config.Default {
			return pool
		}
	}
	return nil
}

// 获取默认连接
func GetDefaultRedis() *Pools {
	return GetRedis("")
}

func (r *Pools) GetKey(key string) string {
	return fmt.Sprintf("%s%s", r.Prefix, key)
}

func (r *Pools) GetClient() *redis.Client {
	return r.client
}

func (r *Pools) Set(k, v string, ex time.Duration) error {
	k = r.GetKey(k)
	err := r.client.Set(ctx, k, v, ex).Err()
	if err != nil {
		// 不记录 value，避免密码、token 等敏感信息进入日志。
		log.Error().Err(err).Str("type", "Redis").Str("method", "Set").Str("key", k).Msg("redis set error")
	}
	return err
}

func (r *Pools) Del(k string) error {
	k = r.GetKey(k)
	err := r.client.Del(ctx, k).Err()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "Del").Str("key", k).Msg("redis del error")
		return err
	}
	return nil
}

func (r *Pools) SetNXEX(k, v string, ex time.Duration) (bool, error) {
	k = r.GetKey(k)
	res, err := r.client.SetNX(ctx, k, v, ex).Result()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "SetNXEX").Str("key", k).Msg("redis setnx error")
		return false, err
	}
	return res, nil
}

func (r *Pools) Expire(k string, ex time.Duration) error {
	k = r.GetKey(k)
	err := r.client.Expire(ctx, k, ex).Err()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "Expire").Str("key", k).Msg("redis expire error")
		}
		return err
	}
	return nil
}

// GetString 获取字符串值；key 不存在或出错时返回空串。
func (r *Pools) GetString(k string) string {
	k = r.GetKey(k)
	res, err := r.client.Get(ctx, k).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		log.Error().Err(err).Str("type", "Redis").Str("method", "Get").Str("key", k).Msg("redis get error")
	}
	return res
}

func (r *Pools) BatchPushQueue(k string, values []string) (err error) {
	if len(values) == 0 {
		return nil
	}
	k = r.GetKey(k)
	err = r.client.LPush(ctx, k, values).Err()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "LPush").Str("key", k).Int("value_count", len(values)).Msg("redis batch lpush error")
		}
	}
	return err
}

func (r *Pools) PopQueue(k string, timeout time.Duration) (data string, err error) {
	k = r.GetKey(k)
	nameAndData, err := r.client.BRPop(ctx, timeout, k).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "BRPop").Str("key", k).Msg("redis brpop error")
		}
		return "", err
	}
	if len(nameAndData) > 1 {
		data = nameAndData[1]
	}
	return data, nil
}

func (r *Pools) LPush(k string, v string) error {
	k = r.GetKey(k)
	err := r.client.LPush(ctx, k, v).Err()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "LPush").Str("key", k).Msg("redis lpush error")
		return err
	}
	return nil
}

func (r *Pools) HGet(key, field string) (string, error) {
	key = r.GetKey(key)
	res, err := r.client.HGet(ctx, key, field).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "HGet").Str("key", key).Str("field", field).Msg("redis hget error")
		}
		return "", err
	}
	return res, nil
}

func (r *Pools) HGetAll(k string) (map[string]string, error) {
	k = r.GetKey(k)
	res, err := r.client.HGetAll(ctx, k).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "HGetAll").Str("key", k).Msg("redis hgetall error")
		}
		return nil, err
	}
	return res, nil
}

func (r *Pools) SMembers(key string) ([]string, error) {
	key = r.GetKey(key)
	res, err := r.client.SMembers(ctx, key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "SMembers").Str("key", key).Msg("redis smembers error")
		}
		return nil, err
	}
	return res, nil
}

// hlen
func (r *Pools) HLen(key string) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.HLen(ctx, key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "HLen").Str("key", key).Msg("redis hlen error")
		}
		return res, err
	}
	return res, nil
}

func (r *Pools) HSet(key, field string, value string) error {
	key = r.GetKey(key)
	err := r.client.HSet(ctx, key, field, value).Err()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "HSet").Str("key", key).Str("field", field).Msg("redis hset error")
		}
		return err
	}
	return nil
}

// HMSet command:
// Sets the specified fields to their respective values in the hash stored at key.
// This command overwrites any existing fields in the hash.
// If key does not exist, a new key holding a hash is created.
func (r *Pools) HMSet(key string, values map[string]interface{}) error {
	key = r.GetKey(key)
	err := r.client.HMSet(ctx, key, values).Err()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "HMSet").Str("key", key).Int("field_count", len(values)).Msg("redis hmset error")
		return err
	}
	return nil
}

// HDel command:
func (r *Pools) HDel(key string, fields []string) error {
	key = r.GetKey(key)
	err := r.client.HDel(ctx, key, fields...).Err()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "HDel").Str("key", key).Int("field_count", len(fields)).Msg("redis hdel error")
		return err
	}
	return nil
}

// zdd command:
func (r *Pools) ZAdd(key string, score int64, member interface{}) error {
	key = r.GetKey(key)
	err := r.client.ZAdd(ctx, key, redis.Z{Score: float64(score), Member: member}).Err()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "ZAdd").Str("key", key).Msg("redis zadd error")
		return err
	}
	return nil
}

// zdd command:
func (r *Pools) Exists(key string) (bool, error) {
	key = r.GetKey(key)
	res, err := r.client.Exists(ctx, key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "Exists").Str("key", key).Msg("redis exists error")
		}
		return false, err
	}
	return res > 0, nil
}

// 获取整个集合元素
func (r *Pools) ZRangeAll(key string) ([]string, error) {
	key = r.GetKey(key)
	res, err := r.client.ZRange(ctx, key, 0, -1).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "ZRange").Str("key", key).Msg("redis zrange error")
		}
		return res, err
	}
	return res, nil
}

// 删除集合元素
func (r *Pools) ZRem(key string, members []string) error {
	key = r.GetKey(key)
	args := make([]interface{}, 0, len(members))
	for _, member := range members {
		args = append(args, member)
	}
	err := r.client.ZRem(ctx, key, args...).Err()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "ZRem").Str("key", key).Msg("redis zrem error")
		return err
	}
	return nil
}

// 删除集合元素
func (r *Pools) ZCard(key string) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.ZCard(ctx, key).Result()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "ZCard").Str("key", key).Msg("redis zcard error")
		return res, err
	}
	return res, nil
}

func (r *Pools) Incr(key string) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.Incr(ctx, key).Result()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "Incr").Str("key", key).Msg("redis incr error")
		return res, err
	}
	return res, nil
}

func (r *Pools) Decr(key string) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.Decr(ctx, key).Result()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "Decr").Str("key", key).Msg("redis decr error")
		return res, err
	}
	return res, nil
}

// bitmap
func (r *Pools) SetBit(key string, offset int64, val int) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.SetBit(ctx, key, offset, val).Result()
	if err != nil {
		log.Error().Err(err).Str("type", "Redis").Str("method", "SetBit").Str("key", key).Msg("redis setbit error")
		return res, err
	}
	return res, nil
}

func (r *Pools) GetBit(key string, offset int64) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.GetBit(ctx, key, offset).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "GetBit").Str("key", key).Msg("redis getbit error")
		}
		return res, err
	}
	return res, nil
}

func (r *Pools) BitCount(key string, start int64, end int64) (int64, error) {
	key = r.GetKey(key)
	bc := redis.BitCount{
		Start: start,
		End:   end,
	}
	res, err := r.client.BitCount(ctx, key, &bc).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "BitCount").Str("key", key).Msg("redis bitcount error")
		}
		return res, err
	}
	return res, nil
}

func (r *Pools) bitOp(op string, destKey string, keys []string, fn func(context.Context, string, ...string) *redis.IntCmd) (int64, error) {
	destKey = r.GetKey(destKey)
	mkeys := make([]string, 0, len(keys))
	for _, ky := range keys {
		mkeys = append(mkeys, r.GetKey(ky))
	}
	res, err := fn(ctx, destKey, mkeys...).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "BitOp"+op).Str("key", destKey).Msg("redis bitop error")
		}
		return res, err
	}
	return res, nil
}

func (r *Pools) BitOpAnd(destKey string, keys ...string) (int64, error) {
	return r.bitOp("And", destKey, keys, r.client.BitOpAnd)
}

func (r *Pools) BitOpOr(destKey string, keys ...string) (int64, error) {
	return r.bitOp("Or", destKey, keys, r.client.BitOpOr)
}

func (r *Pools) BitOpXor(destKey string, keys ...string) (int64, error) {
	return r.bitOp("Xor", destKey, keys, r.client.BitOpXor)
}

func (r *Pools) BitOpNot(destKey string, key string) (int64, error) {
	destKey = r.GetKey(destKey)
	key = r.GetKey(key)
	res, err := r.client.BitOpNot(ctx, destKey, key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "BitOpNot").Str("key", destKey).Msg("redis bitopnot error")
		}
		return res, err
	}
	return res, nil
}

func (r *Pools) BitPos(key string, bit int64, pos ...int64) (int64, error) {
	key = r.GetKey(key)
	res, err := r.client.BitPos(ctx, key, bit, pos...).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			log.Error().Err(err).Str("type", "Redis").Str("method", "BitPos").Str("key", key).Msg("redis bitpos error")
		}
		return res, err
	}
	return res, nil
}

// Pipeline
func (r *Pools) Pipeline() redis.Pipeliner {
	return r.client.Pipeline()
}

// queryField 将字段值编码为稳定的 hash field。不同字段值（以及不同字段数量）不会冲突。
func queryField(fields ...interface{}) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = fmt.Sprintf("%v", f)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, "\x1f")))
}

func (r *Pools) queryCacheTTL() time.Duration {
	if r.Config.QueryCacheTTL > 0 {
		return time.Duration(r.Config.QueryCacheTTL) * time.Second
	}
	return defaultQueryCacheTTL
}

// Query 读取查询缓存。缓存不存在返回 ErrCacheNotFound，反序列化失败返回错误。
func (r *Pools) Query(key string, data interface{}, fields ...interface{}) error {
	field := queryField(fields...)
	cacheStr, err := r.HGet(key, field)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return ErrCacheNotFound
		}
		return err
	}
	if cacheStr == "" {
		return ErrCacheNotFound
	}
	if err := json.Unmarshal([]byte(cacheStr), data); err != nil {
		return fmt.Errorf("cache: decode query cache: %w", err)
	}
	return nil
}

// SaveQuery 保存查询缓存，并为整个 hash 刷新过期时间（RedisConfig.QueryCacheTTL，默认 3600 秒）。
func (r *Pools) SaveQuery(key string, data interface{}, fields ...interface{}) error {
	field := queryField(fields...)
	cacheStr, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err := r.HSet(key, field, string(cacheStr)); err != nil {
		return err
	}
	return r.Expire(key, r.queryCacheTTL())
}
