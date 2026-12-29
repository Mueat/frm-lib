package curl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/ddliu/go-httpclient"
)

const (
	DefaultConnectTimeout = 3
	DefaultTimeout        = 60
	// maxResponseBytes BindResponse 允许读取的最大响应体（32 MiB）。
	maxResponseBytes = 32 << 20
)

type Opts struct {
	// 链接超时时间，单位：秒，默认：3秒
	ConnectTimeout int64
	// 请求超时时间，单位：秒，默认：60秒
	Timeout int64
	// User-Agent
	UserAgent string
	// 请求发起前执行的方法
	BeforeRequestFun func(*http.Client, *http.Request)
	// 重试次数：0 表示不重试（仅请求一次）；1 表示失败后最多再重试一次。
	Retry uint
	// 是否开启Debug
	Debug bool
}

type Client struct {
	Options    Opts
	Tried      uint
	HttpClient *httpclient.HttpClient
	mu         sync.Mutex
}

// New curl client
func New(options Opts) *Client {
	hmap := httpclient.Map{}
	if options.ConnectTimeout > 0 {
		hmap[httpclient.OPT_CONNECTTIMEOUT] = int(options.ConnectTimeout)
	} else {
		hmap[httpclient.OPT_CONNECTTIMEOUT] = DefaultConnectTimeout
	}

	if options.Timeout > 0 {
		hmap[httpclient.OPT_TIMEOUT] = int(options.Timeout)
	} else {
		hmap[httpclient.OPT_TIMEOUT] = DefaultTimeout
	}

	if options.UserAgent != "" {
		hmap[httpclient.OPT_USERAGENT] = options.UserAgent
	}

	if options.BeforeRequestFun != nil {
		hmap[httpclient.OPT_BEFORE_REQUEST_FUNC] = options.BeforeRequestFun
	}

	if options.Debug {
		hmap[httpclient.OPT_DEBUG] = options.Debug
	}

	client := Client{}
	client.HttpClient = httpclient.NewHttpClient().Defaults(hmap)
	client.Options = options
	client.Tried = 0
	return &client
}

// Do 发起 http 请求。网络错误或 5xx 响应会按 Opts.Retry 重试；
// 每次调用都会重置 Tried 计数，Client 复用不会耗尽重试次数。同一 Client 的并发调用会被串行化。
func (c *Client) Do(method string, url string, data interface{}, headers map[string]string) (*httpclient.Response, error) {
	if c == nil || c.HttpClient == nil {
		return nil, fmt.Errorf("curl: client is nil")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		return nil, fmt.Errorf("curl: method is empty")
	}
	maxAttempts := int(c.Options.Retry) + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var lastResp *httpclient.Response
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		c.Tried = uint(attempt)
		resp, err := c.doOnce(method, url, data, headers)
		lastResp, lastErr = resp, err
		retryable := err != nil || (resp != nil && resp.StatusCode >= 500)
		if !retryable || attempt == maxAttempts {
			return resp, err
		}
		// 丢弃并关闭上一次响应体，避免重试导致连接泄漏。
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			_ = resp.Body.Close()
		}
	}
	return lastResp, lastErr
}

func (c *Client) doOnce(method string, target string, data interface{}, headers map[string]string) (*httpclient.Response, error) {
	isJSON := false
	for k, v := range headers {
		if strings.EqualFold(k, "Content-Type") && strings.Contains(strings.ToLower(v), "application/json") {
			isJSON = true
		}
	}
	hc := c.HttpClient.WithHeaders(headers)

	switch method {
	case http.MethodGet:
		vals, err := toUrlValues(data)
		if err != nil {
			return nil, err
		}
		return hc.Get(target, vals)
	case http.MethodDelete:
		vals, err := toUrlValues(data)
		if err != nil {
			return nil, err
		}
		return hc.Delete(target, vals)
	case http.MethodPost:
		if isJSON {
			return hc.PostJson(target, data)
		}
		vals, err := toUrlValues(data)
		if err != nil {
			return nil, err
		}
		return hc.Post(target, vals)
	case http.MethodPut:
		if isJSON {
			return hc.PutJson(target, data)
		}
		body, err := encodeBody(data, false)
		if err != nil {
			return nil, err
		}
		if body == nil {
			body = bytes.NewReader(nil)
		}
		return hc.Put(target, body)
	default:
		body, err := encodeBody(data, isJSON)
		if err != nil {
			return nil, err
		}
		return hc.Do(method, target, headers, body)
	}
}

func encodeBody(data interface{}, isJSON bool) (io.Reader, error) {
	if data == nil {
		return nil, nil
	}
	switch v := data.(type) {
	case io.Reader:
		return v, nil
	case []byte:
		return bytes.NewReader(v), nil
	case string:
		return strings.NewReader(v), nil
	}
	if isJSON {
		b, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		return bytes.NewReader(b), nil
	}
	if vals, err := toUrlValues(data); err == nil {
		return strings.NewReader(vals.Encode()), nil
	}
	b, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}

// BindResponse 将响应体按 JSON 解码到 bindData。
// 非 2xx 状态码、空响应或超过 32MiB 的响应会返回错误。
func BindResponse(resp *httpclient.Response, bindData interface{}) error {
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("curl: response is nil")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("curl: unexpected http status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(b) > maxResponseBytes {
		return fmt.Errorf("curl: response body exceeds %d bytes", maxResponseBytes)
	}
	return json.Unmarshal(b, bindData)
}

func toUrlValues(v interface{}) (url.Values, error) {
	switch t := v.(type) {
	case url.Values:
		return t, nil
	case map[string][]string:
		return url.Values(t), nil
	case map[string]string:
		rst := make(url.Values)
		for k, v := range t {
			rst.Add(k, v)
		}
		return rst, nil
	case map[string]interface{}:
		rst := make(url.Values)
		for k, v := range t {
			rst.Add(k, fmt.Sprintf("%v", v))
		}
		return rst, nil
	case nil:
		return make(url.Values), nil
	default:
		return nil, fmt.Errorf("curl: unsupported query/body type %T", v)
	}
}
