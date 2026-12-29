package http

import (
	"encoding/json"
	"errors"
	"math"
	"mime/multipart"
	"strconv"

	"github.com/Mueat/frm-lib/log"
	"github.com/gin-gonic/gin"
)

// ErrBodyKeyNotFound 请求体 JSON 中不存在指定 key 时返回。
var ErrBodyKeyNotFound = errors.New("bodyKeyNotFound")

type Request struct {
	Ctx  *gin.Context
	Body map[string]interface{}
}

// 获取body数据
func (r *Request) GetBody() []byte {
	if r == nil || r.Ctx == nil {
		return nil
	}
	bodyInter, ok := r.Ctx.Get("body")
	if !ok {
		return nil
	}
	bodyBytes, _ := bodyInter.([]byte)
	return bodyBytes
}

// 绑定
func (r *Request) Bind(v interface{}) error {
	err := json.Unmarshal(r.GetBody(), v)
	if err != nil {
		// 不记录原始请求体，避免密码、token 等敏感信息进入日志。
		log.Error().Err(err).Str("type", ErrPack).Str("name", "request").Str("method", "Bind").Msg("bind request body failed")
	}
	return err
}

func (r *Request) bindMap() error {
	bm := make(map[string]interface{})
	err := r.Bind(&bm)
	if err == nil {
		r.Body = bm
	}
	return err
}

// 获取body中的string
func (r *Request) GetBodyStr(k string) string {
	if r.Body == nil {
		if err := r.bindMap(); err != nil {
			return ""
		}
	}
	if res, ok := r.Body[k].(string); ok {
		return res
	}
	return ""
}

// 获取body中的int64
func (r *Request) GetBodyInt64(k string) int64 {
	if r.Body == nil {
		if err := r.bindMap(); err != nil {
			return 0
		}
	}
	switch res := r.Body[k].(type) {
	case float64:
		if math.IsNaN(res) || res >= math.MaxInt64 || res < math.MinInt64 {
			return 0
		}
		return int64(res)
	case json.Number:
		if i, err := res.Int64(); err == nil {
			return i
		}
	case string:
		if i, err := strconv.ParseInt(res, 10, 64); err == nil {
			return i
		}
	}
	return 0
}

// 获取body中的bool值
func (r *Request) GetBodyBool(k string) bool {
	if r.Body == nil {
		if err := r.bindMap(); err != nil {
			return false
		}
	}
	if res, ok := r.Body[k].(bool); ok {
		return res
	}
	return false
}

// 获取上传文件
func (r *Request) GetFile(fieldName string) (*multipart.FileHeader, error) {
	return r.Ctx.FormFile(fieldName)
}

// 绑定body中特定的key值
func (r *Request) BodyBind(k string, v interface{}) error {
	if r.Body == nil {
		if err := r.bindMap(); err != nil {
			return err
		}
	}
	res, ok := r.Body[k]
	if !ok {
		return ErrBodyKeyNotFound
	}
	bytes, err := json.Marshal(res)
	if err != nil {
		return err
	}
	err = json.Unmarshal(bytes, v)
	return err
}

// 从url的query中获取指定key的内容，如果key不存在，则返回def内容
func (r *Request) GetQuery(key string, def string) string {
	return r.Ctx.DefaultQuery(key, def)
}

// 绑定查询参数
func (r *Request) BindQuery(v interface{}) error {
	return r.Ctx.BindQuery(v)
}

// 从url的params中获取指定key内容
func (r *Request) GetParam(key string) string {
	return r.Ctx.Param(key)
}

// 从form中获取值
func (r *Request) GetForm(key, def string) string {
	return r.Ctx.DefaultPostForm(key, def)
}

// 获取请求头信息
func (r *Request) GetHeader(key string) string {
	return r.Ctx.GetHeader(key)
}

// 获取客户端IP。是否解析 X-Forwarded-For/X-Real-IP 由 ServerConfig.TrustedProxies 控制，
// 默认不信任任何代理头，避免客户端伪造 IP。
func (r *Request) GetIP() string {
	if r == nil || r.Ctx == nil || r.Ctx.Request == nil {
		return ""
	}
	return clientIP(r.Ctx.Request, trustedProxies())
}

// 获取user-agent
func (r *Request) GetUserAgent() string {
	return r.Ctx.Request.UserAgent()
}

// 设置值
func (r *Request) Set(key string, v interface{}) {
	r.Ctx.Set(key, v)
}

// 获取值
func (r *Request) Get(key string) (value interface{}, exists bool) {
	return r.Ctx.Get(key)
}

func (r *Request) GetString(key string) string {
	return r.Ctx.GetString(key)
}

func (r *Request) GetStringMap(key string) map[string]interface{} {
	return r.Ctx.GetStringMap(key)
}

func (r *Request) GetStringMapString(key string) map[string]string {
	return r.Ctx.GetStringMapString(key)
}

func (r *Request) GetStringSlice(key string) []string {
	return r.Ctx.GetStringSlice(key)
}

func (r *Request) GetStringMapStringSlice(key string) map[string][]string {
	return r.Ctx.GetStringMapStringSlice(key)
}

func (r *Request) GetBool(key string) bool {
	return r.Ctx.GetBool(key)
}

func (r *Request) GetInt(key string) int {
	return r.Ctx.GetInt(key)
}

func (r *Request) GetInt64(key string) int64 {
	return r.Ctx.GetInt64(key)
}

func (r *Request) GetUint(key string) uint {
	return r.Ctx.GetUint(key)
}

func (r *Request) GetFloat64(key string) float64 {
	return r.Ctx.GetFloat64(key)
}

// Abort
func (r *Request) Abort() {
	r.Ctx.Abort()
}
