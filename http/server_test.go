package http

import (
	"encoding/json"
	stdErrors "errors"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ferrors "github.com/Mueat/frm-lib/errors"
	"github.com/Mueat/frm-lib/log"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

func doRequest(t *testing.T, s *GinServer, method, target, body, contentType string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.Engine.ServeHTTP(w, req)
	return w
}

func TestMiddlewareOrderUseAndGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := Init(ServerConfig{Environment: TESTING, ApiURLPrefix: "/api"})
	var order []string
	mw := func(name string) RouterFun {
		return func(a *App) {
			order = append(order, name)
		}
	}
	s.Use(mw("u1"), mw("u2"))
	s.Group("/g", []Router{{
		Method: stdhttp.MethodGet,
		URL:    "/x",
		Handler: func(a *App) {
			order = append(order, "handler")
			a.Success("ok")
		},
	}}, mw("g1"), mw("g2"))

	w := doRequest(t, s, stdhttp.MethodGet, "/api/g/x", "", "", nil)
	if w.Code != stdhttp.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	want := "u1,u2,g1,g2,handler"
	if got := strings.Join(order, ","); got != want {
		t.Fatalf("middleware order = %q, want %q", got, want)
	}
}

func TestPrefixJoinAndPatchBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := Init(ServerConfig{Environment: TESTING, ApiURLPrefix: "api/"})
	s.Get("health", func(a *App) { a.Send("healthy") })
	s.Handle(stdhttp.MethodPatch, "/patch", func(a *App) { a.Send(a.GetBodyStr("name")) })

	w := doRequest(t, s, stdhttp.MethodGet, "/api/health", "", "", nil)
	if w.Body.String() != "healthy" {
		t.Fatalf("prefixed route body = %q", w.Body.String())
	}
	w = doRequest(t, s, stdhttp.MethodPatch, "/api/patch", `{"name":"bob"}`, "application/json", nil)
	if w.Body.String() != "bob" {
		t.Fatalf("patch body = %q", w.Body.String())
	}
}

func TestClientIPTrust(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := Init(ServerConfig{Environment: TESTING})
	s.Get("/ip", func(a *App) { a.Send(a.GetIP()) })
	headers := map[string]string{"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "5.6.7.8"}
	w := doRequest(t, s, stdhttp.MethodGet, "/ip", "", "", headers)
	if w.Body.String() != "192.0.2.1" {
		t.Fatalf("untrusted proxy headers should be ignored, got %q", w.Body.String())
	}

	s = Init(ServerConfig{Environment: TESTING, TrustedProxies: []string{"192.0.2.0/24"}})
	s.Get("/ip", func(a *App) { a.Send(a.GetIP()) })
	w = doRequest(t, s, stdhttp.MethodGet, "/ip", "", "", headers)
	if w.Body.String() != "1.2.3.4" {
		t.Fatalf("trusted proxy XFF should be used, got %q", w.Body.String())
	}
}

func TestRespErrorSemantics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := Init(ServerConfig{Environment: TESTING})
	s.Get("/err", func(a *App) {
		a.Resp(nil, ferrors.New(stdErrors.New("boom")))
	})
	w := doRequest(t, s, stdhttp.MethodGet, "/err", "", "", nil)
	var resp ApiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, w.Body.String())
	}
	if resp.Code != ferrors.System || resp.Msg != "boom" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestBodyTooLarge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := Init(ServerConfig{Environment: TESTING, MaxBodyBytes: 16})
	s.Post("/small", func(a *App) { a.Send("ok") })
	w := doRequest(t, s, stdhttp.MethodPost, "/small", `{"name":"0123456789"}`, "application/json", nil)
	if w.Code != stdhttp.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
}

func TestGetBodySafeWithoutMiddleware(t *testing.T) {
	var r Request
	if b := r.GetBody(); b != nil {
		t.Fatalf("GetBody on zero Request = %v", b)
	}
	if ip := r.GetIP(); ip != "" {
		t.Fatalf("GetIP on zero Request = %q", ip)
	}
}

func TestAccessLogFormatAndRedaction(t *testing.T) {
	dir := t.TempDir()
	err := log.Init(map[string]log.LogConfig{
		"access": {
			LogPath:         dir,
			LogName:         "access.log",
			LogLevel:        int8(zerolog.InfoLevel),
			Default:         true,
			AccessLogFormat: `{"method":"$method","path":"$request_uri"}`,
		},
	})
	if err != nil {
		t.Fatalf("log.Init: %v", err)
	}
	defer func() { _ = log.Close() }()

	gin.SetMode(gin.TestMode)
	s := Init(ServerConfig{Environment: TESTING})
	s.SetLogger("access")
	s.Post("/login", func(a *App) {
		a.Success("ok")
	})
	w := doRequest(t, s, stdhttp.MethodPost, "/login", `{"password":"supersecret"}`, "application/json", nil)
	if w.Code != stdhttp.StatusOK {
		t.Fatalf("login status = %d", w.Code)
	}
	if err := log.Close(); err != nil {
		t.Fatalf("log.Close: %v", err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "access.log*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("access log not found: %v, %v", files, err)
	}
	var content strings.Builder
	for _, f := range files {
		b, readErr := os.ReadFile(f)
		if readErr == nil {
			content.Write(b)
		}
	}
	text := content.String()
	if !strings.Contains(text, `"method":"POST"`) || !strings.Contains(text, `"path":"/login"`) {
		t.Fatalf("custom access log format not applied: %s", text)
	}
	if strings.Contains(text, "$method") {
		t.Fatalf("access log should use custom keys only: %s", text)
	}
	if strings.Contains(text, "supersecret") {
		t.Fatalf("request body must not be logged by default: %s", text)
	}
}
