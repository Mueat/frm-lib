package http

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	stdhttp "net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Mueat/frm-lib/errors"
	elog "github.com/Mueat/frm-lib/log"
	"github.com/Mueat/frm-lib/util"
	"github.com/gin-gonic/gin"
)

const (
	DEVELOPMENT = "DEVELOPMENT"
	PRODUCTION  = "PRODUCTION"
	TESTING     = "TESTING"
	UAT         = "UAT"
	CRASH       = "CRASH"
)

const (
	ErrPack = "HTTP"

	defaultMaxBodyBytes      int64 = 8 << 20 // 8 MiB
	defaultReadHeaderTimeout       = 5 * time.Second
	defaultReadTimeout             = 30 * time.Second
	defaultWriteTimeout            = 60 * time.Second
	defaultIdleTimeout             = 120 * time.Second
	defaultShutdownTimeout         = 10 * time.Second
)

// 服务配置
type ServerConfig struct {
	// 服务名称
	Name string
	// 环境 DEVELOPMENT PRODUCTION TESTING UAT CRASH
	Environment string
	// 域名地址
	URL string
	// 接口前缀
	ApiURLPrefix string
	// 时区
	TimeZone string
	// 监听地址
	ListenAddr string
	// TrustedProxies 可信代理列表；nil 表示不信任任何代理头（X-Forwarded-For/X-Real-IP 等）。
	TrustedProxies []string
	// ReadHeaderTimeout 读取请求头超时（秒），<=0 使用默认 5 秒。
	ReadHeaderTimeout int64
	// ReadTimeout 读取请求超时（秒），<=0 使用默认 30 秒。
	ReadTimeout int64
	// WriteTimeout 写响应超时（秒），<=0 使用默认 60 秒。
	WriteTimeout int64
	// IdleTimeout 空闲连接超时（秒），<=0 使用默认 120 秒。
	IdleTimeout int64
	// ShutdownTimeout 优雅关闭等待时间（秒），<=0 使用默认 10 秒。
	ShutdownTimeout int64
	// MaxBodyBytes 单个请求体最大字节数，<=0 使用默认 8 MiB。
	MaxBodyBytes int64
}

// 服务
type GinServer struct {
	Engine *gin.Engine
}

var (
	serverConfigMu sync.RWMutex
	config         ServerConfig
)

func currentConfig() ServerConfig {
	serverConfigMu.RLock()
	defer serverConfigMu.RUnlock()
	return config
}

// 初始化
func Init(conf ServerConfig) *GinServer {
	serverConfigMu.Lock()
	config = conf
	serverConfigMu.Unlock()

	var engine *gin.Engine
	if conf.Environment == DEVELOPMENT {
		engine = gin.Default()
	} else {
		gin.SetMode(gin.ReleaseMode)
		engine = gin.New()
	}

	// 代理头可信范围由 ServerConfig.TrustedProxies 控制，并在 Request.GetIP 中解析。

	// 捕获500错误
	engine.Use(func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				elog.Error().Str("type", ErrPack).Str("name", "server").Str("method", "Recover").
					Interface("panic", r).Str("stack", string(debug.Stack())).Send()
				// 封装通用json返回
				apiResp := ApiResponse{
					Code: errors.InternalServerError,
					Msg:  errors.GetErrorMsg(errors.InternalServerError),
					Data: nil,
				}
				c.PureJSON(stdhttp.StatusOK, apiResp)
			}
		}()
		//加载完 defer recover，继续后续接口调用
		c.Next()
	})

	// 捕获404错误
	engine.NoRoute(func(c *gin.Context) {
		apiResp := ApiResponse{
			Code: errors.NotFound,
			Msg:  errors.GetErrorMsg(errors.NotFound),
			Data: nil,
		}
		c.PureJSON(stdhttp.StatusOK, apiResp)
	})

	maxBody := conf.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = defaultMaxBodyBytes
	}
	// 设置body（限制大小，支持 PATCH）
	engine.Use(setBodyMiddleware(maxBody))

	ser := GinServer{
		Engine: engine,
	}
	return &ser
}

func setBodyMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case stdhttp.MethodPost, stdhttp.MethodPut, stdhttp.MethodDelete, stdhttp.MethodPatch:
		default:
			c.Set("body", []byte{})
			return
		}
		ct := c.ContentType()
		if util.Stripos(ct, "application/json", 0) <= -1 {
			c.Set("body", []byte{})
			return
		}
		limited := stdhttp.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		body, err := io.ReadAll(limited)
		if err != nil {
			var maxErr *stdhttp.MaxBytesError
			if stderrors.As(err, &maxErr) {
				c.AbortWithStatusJSON(stdhttp.StatusRequestEntityTooLarge, ApiResponse{
					Code: errors.Params,
					Msg:  "request body too large",
					Data: nil,
				})
				return
			}
			_ = c.Error(err)
			c.Set("body", []byte{})
			return
		}
		_ = c.Request.Body.Close()
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Set("body", body)
	}
}

// 设置日志
// @param string confName 日志名称
func (s *GinServer) SetLogger(confName string) {
	if !elog.Has(confName) {
		elog.Error().Str("type", ErrPack).Str("name", "server").Str("method", "SetLogger").Msgf("log config %s not found", confName)
		return
	}
	conf := elog.GetConfig(confName)
	if conf == nil {
		return
	}
	// 在注册中间件时取一次服务器 IP，避免每个请求都重新枚举网卡。
	serverIP := util.GetServerIP()

	s.Engine.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()

		now := time.Now()
		l := elog.Get(confName).Info().Str("type", "AccessLog")
		bodyInter, _ := c.Get("body")
		bodyBytes, _ := bodyInter.([]byte)
		mp := map[string]interface{}{
			"$client_ip":            clientIP(c.Request, trustedProxies()),
			"$timestamp":            now.Format(time.RFC3339Nano),
			"$timestamp_unix":       strconv.Itoa(int(now.UnixNano() / 1e6)),
			"$server_addr":          serverIP,
			"$method":               c.Request.Method,
			"$body_size":            c.Writer.Size(),
			"$request_time":         now.Sub(start),
			"$http_host":            c.Request.Host,
			"$http_user_agent":      c.Request.UserAgent(),
			"$status":               c.Writer.Status(),
			"$http_referer":         c.Request.Referer(),
			"$request_uri":          c.Request.URL.String(),
			"$args":                 c.Request.URL.RawQuery,
			"$http_x_forwarded_for": c.Request.Header.Get("X-Forwarded-For"),
			"$error":                c.Errors.ByType(gin.ErrorTypePrivate).String(),
		}
		// 请求体可能包含密码、token 等敏感信息，仅在显式开启 AccessLogBody 时记录。
		if conf.AccessLogBody && len(bodyBytes) > 0 {
			mp["$body"] = string(bodyBytes)
		}

		logSeted := false
		if conf.AccessLogFormat != "" {
			var fmap map[string]string
			if err := json.Unmarshal([]byte(conf.AccessLogFormat), &fmap); err != nil {
				elog.Error().Str("type", ErrPack).Str("name", "server").Str("method", "SetLogger").
					Str("log", confName).Err(err).Msg("invalid AccessLogFormat json, fallback to all fields")
			} else {
				logSeted = true
				for k, v := range fmap {
					if val, ok := mp[v]; ok {
						l = l.Interface(k, val)
					}
				}
			}
		}

		if !logSeted {
			for k, v := range mp {
				l = l.Interface(strings.TrimPrefix(k, "$"), v)
			}
		}

		l.Send()
	})
}

// 启动，支持 Ctrl+C / SIGTERM 优雅关闭。
func (s *GinServer) Start() error {
	conf := currentConfig()
	srv := &stdhttp.Server{
		Addr:              conf.ListenAddr,
		Handler:           s.Engine,
		ReadHeaderTimeout: secondsOrDefault(conf.ReadHeaderTimeout, defaultReadHeaderTimeout),
		ReadTimeout:       secondsOrDefault(conf.ReadTimeout, defaultReadTimeout),
		WriteTimeout:      secondsOrDefault(conf.WriteTimeout, defaultWriteTimeout),
		IdleTimeout:       secondsOrDefault(conf.IdleTimeout, defaultIdleTimeout),
		MaxHeaderBytes:    1 << 20,
	}

	errCh := make(chan error, 1)
	go func() {
		err := srv.ListenAndServe()
		if err != nil && !stderrors.Is(err, stdhttp.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-errCh:
		return err
	case sig := <-sigCh:
		elog.Info().Str("type", ErrPack).Str("name", "server").Str("method", "Start").
			Str("signal", sig.String()).Msg("server shutting down")
		shutdownTimeout := secondsOrDefault(conf.ShutdownTimeout, defaultShutdownTimeout)
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
			return fmt.Errorf("http: graceful shutdown: %w", err)
		}
		return <-errCh
	}
}

func secondsOrDefault(seconds int64, def time.Duration) time.Duration {
	if seconds <= 0 {
		return def
	}
	return time.Duration(seconds) * time.Second
}

// applyURLPrefix 将接口前缀与路径安全拼接。
func applyURLPrefix(prefix, url string) string {
	if prefix == "" {
		return url
	}
	prefix = strings.TrimRight(prefix, "/")
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	if url != "" && !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	return prefix + url
}

// 绑定路由
func (s *GinServer) Handle(method string, url string, handlers ...RouterFun) {
	url = applyURLPrefix(currentConfig().ApiURLPrefix, url)
	ginHandlers := make([]gin.HandlerFunc, 0, len(handlers))
	for _, fun := range handlers {
		f := fun
		ginHandlers = append(ginHandlers, func(c *gin.Context) {
			app := InitApp(c)
			f(&app)
		})
	}
	s.Engine.Handle(method, url, ginHandlers...)
}

// 静态文件绑定
func (s *GinServer) Static(url string, dir string) {
	s.Engine.Static(url, dir)
}

func (s *GinServer) LoadHTMLGlob(pattern string) {
	s.Engine.LoadHTMLGlob(pattern)
}

// 绑定POST请求
func (s *GinServer) Post(url string, handlers ...RouterFun) {
	s.Handle(stdhttp.MethodPost, url, handlers...)
}

// 绑定GET请求
func (s *GinServer) Get(url string, handlers ...RouterFun) {
	s.Handle(stdhttp.MethodGet, url, handlers...)
}

// 设置中间件
func (s *GinServer) Use(funs ...RouterFun) {
	for _, fun := range funs {
		f := fun
		s.Engine.Use(func(c *gin.Context) {
			app := InitApp(c)
			f(&app)
		})
	}
}

// 设置组
func (s *GinServer) Group(groupURL string, routers []Router, middlewares ...RouterFun) {
	groupURL = applyURLPrefix(currentConfig().ApiURLPrefix, groupURL)
	gp := s.Engine.Group(groupURL)
	midds := make([]gin.HandlerFunc, 0, len(middlewares))
	for _, fun := range middlewares {
		f := fun
		midds = append(midds, func(c *gin.Context) {
			app := InitApp(c)
			f(&app)
		})
	}
	gp.Use(midds...)
	for _, r := range routers {
		route := r
		gp.Handle(route.Method, route.URL, func(c *gin.Context) {
			app := InitApp(c)
			route.Handler(&app)
		})
	}
}

// 是否是开发环境
func IsDevelopment() bool {
	return currentConfig().Environment == DEVELOPMENT
}

// 是否是测试环境
func IsTesting() bool {
	return currentConfig().Environment == TESTING
}

// 是否是正式环境
func IsProduction() bool {
	return currentConfig().Environment == PRODUCTION
}

// IsProdcution 保留旧名称以兼容现有调用，等价于 IsProduction。
// Deprecated: use IsProduction.
func IsProdcution() bool {
	return IsProduction()
}

// 是否是预发环境
func IsUat() bool {
	return currentConfig().Environment == UAT
}

// 是否是crash环境
func IsCrash() bool {
	return currentConfig().Environment == CRASH
}
