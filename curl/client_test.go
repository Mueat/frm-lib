package curl

import (
	"encoding/json"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestRetryAndClientReuse(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if r.URL.Path == "/flaky" && n <= 2 {
			w.WriteHeader(stdhttp.StatusInternalServerError)
			_, _ = w.Write([]byte("temporary"))
			return
		}
		if r.URL.Path == "/always500" {
			w.WriteHeader(stdhttp.StatusInternalServerError)
			_, _ = w.Write([]byte("always failing"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(Opts{Retry: 2, Timeout: 5, ConnectTimeout: 2})
	resp, err := c.Do(stdhttp.MethodGet, srv.URL+"/flaky", nil, nil)
	if err != nil {
		t.Fatalf("Do flaky error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if c.Tried != 3 {
		t.Fatalf("Tried = %d, want 3 (1 initial + 2 retries)", c.Tried)
	}
	if attempts != 3 {
		t.Fatalf("server attempts = %d, want 3", attempts)
	}

	// 同一个 Client 再次调用应重新计数，不因上次 Tried=3 而不再重试。
	resp2, err := c.Do(stdhttp.MethodGet, srv.URL+"/ok", nil, nil)
	if err != nil {
		t.Fatalf("second Do error: %v", err)
	}
	defer resp2.Body.Close()
	if c.Tried != 1 || attempts != 4 {
		t.Fatalf("client reuse: Tried=%d attempts=%d, want 1 and 4", c.Tried, attempts)
	}

	// Retry=0 只请求一次。
	c0 := New(Opts{})
	before := attempts
	resp3, err := c0.Do(stdhttp.MethodGet, srv.URL+"/always500", nil, nil)
	if err != nil {
		t.Fatalf("Retry=0 Do error: %v", err)
	}
	defer resp3.Body.Close()
	if attempts != before+1 || c0.Tried != 1 {
		t.Fatalf("Retry=0 attempts=%d Tried=%d", attempts-before, c0.Tried)
	}
	if resp3.StatusCode != 500 {
		t.Fatalf("Retry=0 status = %d, want 500", resp3.StatusCode)
	}
}

func TestMethodsAndBodies(t *testing.T) {
	var mu sync.Mutex
	var last struct {
		method string
		ctype  string
		body   string
		query  string
	}
	srv := httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		last.method = r.Method
		last.ctype = r.Header.Get("Content-Type")
		last.body = string(b)
		last.query = r.URL.RawQuery
		if r.URL.Path == "/form" {
			r.Body = io.NopCloser(strings.NewReader(string(b)))
			_ = r.ParseForm()
			last.body = r.FormValue("a")
			last.ctype = "form"
		}
		mu.Unlock()
		if r.URL.Path == "/error" {
			w.WriteHeader(stdhttp.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(Opts{Timeout: 5})
	snapshot := func() (string, string, string, string) {
		mu.Lock()
		defer mu.Unlock()
		return last.method, last.ctype, last.body, last.query
	}

	// POST JSON
	resp, err := c.Do(stdhttp.MethodPost, srv.URL+"/json", map[string]interface{}{"name": "bob"}, map[string]string{"Content-Type": "application/json"})
	if err != nil {
		t.Fatalf("POST json error: %v", err)
	}
	var out map[string]interface{}
	if err := BindResponse(resp, &out); err != nil || out["ok"] != true {
		t.Fatalf("BindResponse = %v, %v", out, err)
	}
	if m, ctype, body, _ := snapshot(); m != "POST" || !strings.Contains(ctype, "application/json") || !strings.Contains(body, `"bob"`) {
		t.Fatalf("POST json recorded: %s %s %s", m, ctype, body)
	}

	// POST form
	resp, err = c.Do(stdhttp.MethodPost, srv.URL+"/form", map[string]string{"a": "1"}, nil)
	if err != nil {
		t.Fatalf("POST form error: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if _, _, body, _ := snapshot(); body != "1" {
		t.Fatalf("POST form body = %q", body)
	}

	// PUT raw text
	resp, err = c.Do(stdhttp.MethodPut, srv.URL+"/put", "raw-body", map[string]string{"Content-Type": "text/plain"})
	if err != nil {
		t.Fatalf("PUT raw error: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if m, _, body, _ := snapshot(); m != "PUT" || body != "raw-body" {
		t.Fatalf("PUT raw recorded: %s %q", m, body)
	}

	// PUT JSON
	resp, err = c.Do(stdhttp.MethodPut, srv.URL+"/put", map[string]interface{}{"x": 1}, map[string]string{"Content-Type": "application/json"})
	if err != nil {
		t.Fatalf("PUT json error: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if _, _, body, _ := snapshot(); !strings.Contains(body, `"x":1`) {
		t.Fatalf("PUT json body = %q", body)
	}

	// PATCH（旧实现会静默返回 nil, nil，现在应真正发出请求）
	resp, err = c.Do(stdhttp.MethodPatch, srv.URL+"/patch", map[string]interface{}{"x": 2}, map[string]string{"Content-Type": "application/json"})
	if err != nil {
		t.Fatalf("PATCH error: %v", err)
	}
	if resp == nil {
		t.Fatalf("PATCH returned nil response")
	}
	if err := BindResponse(resp, &out); err != nil || out["ok"] != true {
		t.Fatalf("PATCH BindResponse = %v, %v", out, err)
	}
	if m, _, body, _ := snapshot(); m != "PATCH" || !strings.Contains(body, `"x":2`) {
		t.Fatalf("PATCH recorded: %s %q", m, body)
	}

	// DELETE with query params
	resp, err = c.Do(stdhttp.MethodDelete, srv.URL+"/delete", map[string]string{"q": "1"}, nil)
	if err != nil {
		t.Fatalf("DELETE error: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if m, _, _, q := snapshot(); m != "DELETE" || q != "q=1" {
		t.Fatalf("DELETE recorded: %s %q", m, q)
	}

	// OPTIONS via generic path
	resp, err = c.Do(stdhttp.MethodOptions, srv.URL+"/options", nil, nil)
	if err != nil {
		t.Fatalf("OPTIONS error: %v", err)
	}
	if resp == nil {
		t.Fatalf("OPTIONS returned nil response")
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if m, _, _, _ := snapshot(); m != "OPTIONS" {
		t.Fatalf("OPTIONS recorded method = %s", m)
	}

	// 不支持的数据类型应返回 error 而不是 panic。
	if _, err := c.Do(stdhttp.MethodGet, srv.URL+"/ok", struct{ X int }{1}, nil); err == nil {
		t.Fatalf("unsupported query type should error")
	}

	// 非 2xx 响应 BindResponse 返回错误。
	resp, err = c.Do(stdhttp.MethodGet, srv.URL+"/error", nil, nil)
	if err != nil {
		t.Fatalf("GET /error err: %v", err)
	}
	if err := BindResponse(resp, &out); err == nil {
		t.Fatalf("BindResponse on 500 should error")
	}

	// BindResponse 可解析正常 JSON。
	resp, err = c.Do(stdhttp.MethodGet, srv.URL+"/ok", nil, nil)
	if err != nil {
		t.Fatalf("GET /ok error: %v", err)
	}
	out = nil
	if err := BindResponse(resp, &out); err != nil || out["ok"] != true {
		t.Fatalf("BindResponse /ok = %v, %v", out, err)
	}

	// 校验 JSON 编解码辅助无副作用。
	b, _ := json.Marshal(out)
	if string(b) == "" {
		t.Fatalf("unexpected empty json")
	}
}

func TestNilClient(t *testing.T) {
	var c *Client
	if _, err := c.Do("GET", "http://127.0.0.1", nil, nil); err == nil {
		t.Fatalf("nil client should error")
	}
	if err := BindResponse(nil, nil); err == nil {
		t.Fatalf("nil response should error")
	}
}
