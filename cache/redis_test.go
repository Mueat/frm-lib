package cache

import (
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func setupRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	mr := miniredis.RunT(t)
	err := InitRedis(map[string]RedisConfig{
		"main":    {Addr: mr.Addr(), Prefix: "t:", Default: true, QueryCacheTTL: 60},
		"replica": {Addr: mr.Addr(), Prefix: "r:"},
	})
	if err != nil {
		t.Fatalf("InitRedis error: %v", err)
	}
	t.Cleanup(func() { _ = CloseRedis() })
	return mr
}

func TestInitRedisAndLookup(t *testing.T) {
	setupRedis(t)
	if GetRedis("main") == nil || GetRedis("replica") == nil {
		t.Fatalf("pools not registered")
	}
	if GetRedis("") != GetRedis("main") {
		t.Fatalf("default pool mismatch")
	}
	if GetRedis("typo") != nil {
		t.Fatalf("unknown name must not silently fall back to default")
	}
	if err := InitRedis(map[string]RedisConfig{"bad": {Addr: ""}}); err == nil {
		t.Fatalf("empty addr should error")
	}
	if GetRedis("main") == nil {
		t.Fatalf("existing pools should be preserved on failed InitRedis")
	}
}

func TestInitRedisPingFailurePreservesOld(t *testing.T) {
	setupRedis(t)
	old := GetRedis("main")
	mr := miniredis.RunT(t)
	addr := mr.Addr()
	mr.Close()
	if err := InitRedis(map[string]RedisConfig{"bad": {Addr: addr, Default: true}}); err == nil {
		t.Fatalf("pinging a closed redis should fail")
	}
	if GetRedis("main") != old {
		t.Fatalf("old pools should be preserved on ping failure")
	}
}

func TestRedisBasicAndPrefix(t *testing.T) {
	mr := setupRedis(t)
	r := GetRedis("main")
	if err := r.Set("k", "v", time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, err := mr.Get("t:k"); err != nil || got != "v" {
		t.Fatalf("stored value = %q, %v", got, err)
	}
	if got := r.GetString("k"); got != "v" {
		t.Fatalf("GetString = %q", got)
	}
	if ok, err := r.Exists("k"); err != nil || !ok {
		t.Fatalf("Exists = %v, %v", ok, err)
	}
	if ok, err := r.SetNXEX("k", "v2", time.Minute); err != nil || ok {
		t.Fatalf("SetNXEX existing = %v, %v", ok, err)
	}
	if err := r.Expire("k", 30*time.Second); err != nil {
		t.Fatalf("Expire: %v", err)
	}
	if ttl := mr.TTL("t:k"); ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("TTL = %v", ttl)
	}
	if err := r.Del("k"); err != nil {
		t.Fatalf("Del: %v", err)
	}
	if r.GetString("k") != "" {
		t.Fatalf("deleted key should be empty")
	}
}

func TestQueryCache(t *testing.T) {
	mr := setupRedis(t)
	r := GetRedis("main")

	type payload struct {
		Name string `json:"name"`
	}
	var out payload
	err := r.Query("missing", &out, "a", 1)
	if !errors.Is(err, ErrCacheNotFound) {
		t.Fatalf("missing cache err = %v, want ErrCacheNotFound", err)
	}

	if err := r.SaveQuery("q", payload{Name: "a1"}, "a", 1); err != nil {
		t.Fatalf("SaveQuery: %v", err)
	}
	if ttl := mr.TTL("t:q"); ttl <= 0 || ttl > 60*time.Second {
		t.Fatalf("query cache TTL = %v", ttl)
	}
	if err := r.Query("q", &out, "a", 1); err != nil || out.Name != "a1" {
		t.Fatalf("Query = %+v, %v", out, err)
	}

	// 不同字段值不应命中同一缓存。
	if err := r.SaveQuery("q", payload{Name: "a2"}, "a", 2); err != nil {
		t.Fatalf("SaveQuery 2: %v", err)
	}
	out = payload{}
	if err := r.Query("q", &out, "a", 1); err != nil || out.Name != "a1" {
		t.Fatalf("field collision: got %+v, %v", out, err)
	}
	out = payload{}
	if err := r.Query("q", &out, "a", 2); err != nil || out.Name != "a2" {
		t.Fatalf("field collision 2: got %+v, %v", out, err)
	}
	// 不同字段数量不应冲突。
	if err := r.SaveQuery("q", payload{Name: "multi"}, "a", "b"); err != nil {
		t.Fatalf("SaveQuery multi: %v", err)
	}
	out = payload{}
	if err := r.Query("q", &out, "a", "b"); err != nil || out.Name != "multi" {
		t.Fatalf("multi field query: %+v, %v", out, err)
	}

	// 损坏的缓存应返回错误而不是被当作成功。
	if err := r.GetClient().HSet(ctx, "t:q", queryField("broken"), "not-json").Err(); err != nil {
		t.Fatalf("seed corrupt cache: %v", err)
	}
	if err := r.Query("q", &out, "broken"); err == nil {
		t.Fatalf("corrupt cache should return error")
	}
}

func TestCloseRedis(t *testing.T) {
	setupRedis(t)
	if err := CloseRedis(); err != nil {
		t.Fatalf("CloseRedis: %v", err)
	}
	if GetRedis("main") != nil || GetRedis("") != nil {
		t.Fatalf("pools should be cleared after CloseRedis")
	}
	if err := CloseRedis(); err != nil {
		t.Fatalf("second CloseRedis should be a no-op: %v", err)
	}
}
