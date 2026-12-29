package captcha

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"strings"
	"sync"

	"github.com/afocus/captcha"
)

var (
	capMu sync.Mutex
	cap   *captcha.Captcha
)

const codeChars = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// InitCaptcha 初始化验证码，可重复调用。字体文件不存在或加载失败时返回 error。
func InitCaptcha(fontFile string) error {
	if strings.TrimSpace(fontFile) == "" {
		return fmt.Errorf("captcha: font file is empty")
	}
	if _, err := os.Stat(fontFile); err != nil {
		return fmt.Errorf("captcha: font file: %w", err)
	}
	c := captcha.New()
	if err := c.SetFont(fontFile); err != nil {
		return fmt.Errorf("captcha: load font: %w", err)
	}
	c.SetDisturbance(captcha.MEDIUM)
	c.SetFrontColor(color.RGBA{255, 255, 255, 255})
	c.SetBkgColor(color.RGBA{0, 0, 0, 255}, color.RGBA{0, 0, 0, 255}, color.RGBA{0, 0, 0, 255})

	capMu.Lock()
	cap = c
	capMu.Unlock()
	return nil
}

type Captcha struct {
	ID   string `json:"captcha_id"`
	Code string `json:"-"` // 正确答案，禁止直接序列化返回给前端；应服务端保存（如 Redis）用于校验
	// Image 为 data:image/png;base64,... 格式。
	Image string `json:"image"`
}

// randomCode 使用 crypto/rand 生成去掉易混淆字符的验证码答案。
func randomCode(n int) (string, error) {
	if n <= 0 {
		n = 4
	}
	limit := 256 - (256 % len(codeChars))
	out := make([]byte, 0, n)
	buf := make([]byte, 1)
	for len(out) < n {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		if int(buf[0]) >= limit {
			continue
		}
		out = append(out, codeChars[int(buf[0])%len(codeChars)])
	}
	return string(out), nil
}

func newCaptchaID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GetCaptchaE 获取验证码信息，未初始化或随机数/编码失败时返回 error。
// 多个并发调用通过互斥锁串行化，避免共享 captcha 实例的 SetSize/CreateCustom 竞争。
func GetCaptchaE(w int, h int) (Captcha, error) {
	capMu.Lock()
	defer capMu.Unlock()
	if cap == nil {
		return Captcha{}, fmt.Errorf("captcha: not initialized, call InitCaptcha first")
	}
	code, err := randomCode(4)
	if err != nil {
		return Captcha{}, fmt.Errorf("captcha: generate code: %w", err)
	}
	id, err := newCaptchaID()
	if err != nil {
		return Captcha{}, fmt.Errorf("captcha: generate id: %w", err)
	}
	cap.SetSize(w, h)
	img := cap.CreateCustom(code)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return Captcha{}, fmt.Errorf("captcha: encode png: %w", err)
	}
	return Captcha{
		ID:    id,
		Code:  code,
		Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

// GetCaptcha 兼容旧签名；出错时返回零值 Captcha。建议新代码使用 GetCaptchaE。
func GetCaptcha(w int, h int) Captcha {
	c, err := GetCaptchaE(w, h)
	if err != nil {
		return Captcha{}
	}
	return c
}
