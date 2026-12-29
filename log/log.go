package log

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	rotatelogs "github.com/lestrrat-go/file-rotatelogs"
	"github.com/rs/zerolog"
)

var (
	logMu     sync.RWMutex
	configs   map[string]LogConfig
	loggers   map[string]*zerolog.Logger
	allWriter []io.Closer
)

type LogConfig struct {
	LogPath         string //保存的日志目录
	LogName         string //保存的日志文件名称；可包含 strftime 指令（如 app.%Y%m%d.log）
	LogLevel        int8   //日志等级（zerolog.Level：-1 Trace, 0 Debug, 1 Info, 2 Warn, 3 Error, 4 Fatal, 5 Panic）
	AccessLogFormat string //请求日志格式（JSON：{"输出字段":"$内置字段"}）
	Default         bool   //是否是默认的日志
	RotationTime    int64  //日志轮转周期（秒），<=0 默认 24 小时
	MaxAge          int64  //日志保留时长（秒），<=0 默认 7 天；与 RotationCount 同时设置时 RotationCount 优先
	RotationCount   uint   //保留最近 N 个日志文件，>0 时生效
	AccessLogBody   bool   //访问日志是否记录原始请求体（可能包含敏感信息），默认 false
}

// Init 初始化日志。可重复调用：全部新日志初始化成功后替换旧配置并关闭旧文件；
// 任一日志初始化失败时返回 error 并保留原有日志配置。
func Init(confs map[string]LogConfig) error {
	newLoggers := make(map[string]*zerolog.Logger, len(confs))
	newWriters := make([]io.Closer, 0, len(confs))
	for name, conf := range confs {
		logger, writer, err := newLogger(conf)
		if err != nil {
			_ = closeWriters(newWriters)
			return fmt.Errorf("log: init %q: %w", name, err)
		}
		newLoggers[name] = logger
		newWriters = append(newWriters, writer)
	}

	logMu.Lock()
	oldWriters := allWriter
	newConfigs := make(map[string]LogConfig, len(confs))
	for k, v := range confs {
		newConfigs[k] = v
	}
	configs = newConfigs
	loggers = newLoggers
	allWriter = newWriters
	logMu.Unlock()

	_ = closeWriters(oldWriters)
	return nil
}

func newLogger(conf LogConfig) (*zerolog.Logger, io.Closer, error) {
	if strings.TrimSpace(conf.LogName) == "" {
		return nil, nil, errors.New("LogName is empty")
	}
	logFile := filepath.Join(conf.LogPath, conf.LogName)
	pattern := logFile
	// 文件名不包含时间格式时追加时间后缀，保证文件真正轮转。
	if !strings.Contains(conf.LogName, "%") {
		pattern = logFile + ".%Y%m%d%H%M%S"
	}
	if err := os.MkdirAll(filepath.Dir(pattern), 0o755); err != nil {
		return nil, nil, fmt.Errorf("create log dir: %w", err)
	}
	rotationTime := conf.RotationTime
	if rotationTime <= 0 {
		rotationTime = 24 * 3600
	}
	opts := []rotatelogs.Option{
		rotatelogs.WithRotationTime(time.Duration(rotationTime) * time.Second),
	}
	if conf.RotationCount > 0 {
		opts = append(opts, rotatelogs.WithRotationCount(conf.RotationCount))
	} else {
		maxAge := conf.MaxAge
		if maxAge <= 0 {
			maxAge = 7 * 24 * 3600
		}
		maxAge -= maxAge % rotationTime
		if maxAge <= 0 {
			maxAge = rotationTime
		}
		opts = append(opts, rotatelogs.WithMaxAge(time.Duration(maxAge)*time.Second))
	}
	rl, err := rotatelogs.New(pattern, opts...)
	if err != nil {
		return nil, nil, err
	}
	l := zerolog.New(rl).Level(zerolog.Level(conf.LogLevel)).With().Timestamp().Caller().Logger()
	return &l, rl, nil
}

func closeWriters(writers []io.Closer) error {
	var firstErr error
	for _, w := range writers {
		if w == nil {
			continue
		}
		if err := w.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Close 关闭全部日志文件并清空配置，可重复调用。
func Close() error {
	logMu.Lock()
	oldWriters := allWriter
	allWriter = nil
	loggers = nil
	configs = nil
	logMu.Unlock()
	return closeWriters(oldWriters)
}

func Has(name string) bool {
	logMu.RLock()
	defer logMu.RUnlock()
	_, ok := loggers[name]
	return ok
}

// 获取全部配置的副本
func GetConfigs() map[string]LogConfig {
	logMu.RLock()
	defer logMu.RUnlock()
	rst := make(map[string]LogConfig, len(configs))
	for k, v := range configs {
		rst[k] = v
	}
	return rst
}

// 根据名称获取配置的副本
func GetConfig(name string) *LogConfig {
	logMu.RLock()
	defer logMu.RUnlock()
	conf, ok := configs[name]
	if !ok {
		return nil
	}
	return &conf
}

// 获取日志处理器。name 为空时返回 Default=true 的日志；显式名称不存在时返回写 stderr 的兜底 logger。
func Get(name string) *zerolog.Logger {
	logMu.RLock()
	defer logMu.RUnlock()
	if name != "" {
		if l, ok := loggers[name]; ok && l != nil {
			return l
		}
	} else {
		for k, conf := range configs {
			if conf.Default {
				if l, ok := loggers[k]; ok && l != nil {
					return l
				}
			}
		}
	}
	fallback := zerolog.New(os.Stderr).With().Timestamp().Logger()
	return &fallback
}

// 设置日志钩子
// @param string name 日志名称
// @param zerolog.Hook hook 钩子
// @param bool all 是否全部日志处理器都启用该钩子
func Hook(name string, hook zerolog.Hook, all bool) {
	if hook == nil {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	for k, l := range loggers {
		if l == nil {
			continue
		}
		if all || k == name {
			hooked := l.Hook(hook)
			loggers[k] = &hooked
		}
	}
}

// 默认的Debug日志处理器
func Debug() *zerolog.Event {
	return Get("").Debug()
}

// 默认的Info日志处理器
func Info() *zerolog.Event {
	return Get("").Info()
}

// 默认的Warn日志处理器
func Warn() *zerolog.Event {
	return Get("").Warn()
}

// 默认的Error日志处理器
func Error() *zerolog.Event {
	return Get("").Error()
}

// 默认的Fatal日志处理器
func Fatal() *zerolog.Event {
	return Get("").Fatal()
}

// 默认的Panic日志处理器
func Panic() *zerolog.Event {
	return Get("").Panic()
}
