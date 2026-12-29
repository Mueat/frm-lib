package captcha

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestRandomCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		code, err := randomCode(4)
		if err != nil {
			t.Fatalf("randomCode error: %v", err)
		}
		if len(code) != 4 {
			t.Fatalf("code length = %d", len(code))
		}
		for _, ch := range code {
			if !strings.ContainsRune(codeChars, ch) {
				t.Fatalf("code %q contains invalid char %q", code, ch)
			}
		}
		seen[code] = true
	}
	if len(seen) < 10 {
		t.Fatalf("randomCode produced too few distinct values: %d", len(seen))
	}
	id1, err := newCaptchaID()
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := newCaptchaID()
	if len(id1) != 32 || id1 == id2 {
		t.Fatalf("captcha id unexpected: %q %q", id1, id2)
	}
}

func TestInitCaptchaErrors(t *testing.T) {
	if err := InitCaptcha(""); err == nil {
		t.Fatalf("empty font path should error")
	}
	if err := InitCaptcha("/definitely/not/exists/font.ttf"); err == nil {
		t.Fatalf("missing font file should error")
	}
}

func TestGetCaptchaNotInitialized(t *testing.T) {
	capMu.Lock()
	old := cap
	cap = nil
	capMu.Unlock()
	defer func() {
		capMu.Lock()
		cap = old
		capMu.Unlock()
	}()
	if _, err := GetCaptchaE(100, 40); err == nil {
		t.Fatalf("uninitialized captcha should error")
	}
	if c := GetCaptcha(100, 40); c.ID != "" || c.Code != "" || c.Image != "" {
		t.Fatalf("legacy GetCaptcha should return zero value on error")
	}
}

func TestGetCaptchaConcurrentAndJSONRedaction(t *testing.T) {
	candidates := []string{
		`C:\Windows\Fonts\arial.ttf`,
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
	}
	font := ""
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			font = p
			break
		}
	}
	if font == "" {
		t.Skipf("no usable font found on %s", runtime.GOOS)
	}
	if err := InitCaptcha(font); err != nil {
		t.Fatalf("InitCaptcha error: %v", err)
	}
	const n = 8
	ids := make([]string, n)
	codes := make([]string, n)
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := GetCaptchaE(120, 40)
			if err != nil {
				errCh <- err
				return
			}
			ids[i] = c.ID
			codes[i] = c.Code
			if !strings.HasPrefix(c.Image, "data:image/png;base64,") {
				errCh <- os.ErrInvalid
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent GetCaptchaE error: %v", err)
	}
	seenIDs := map[string]bool{}
	for i := 0; i < n; i++ {
		if len(codes[i]) != 4 || seenIDs[ids[i]] {
			t.Fatalf("unexpected code/id at %d: %q %q", i, codes[i], ids[i])
		}
		seenIDs[ids[i]] = true
	}
	c, err := GetCaptchaE(120, 40)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["code"]; ok {
		t.Fatalf("captcha answer must not be serialized: %s", b)
	}
	if m["captcha_id"] != c.ID || m["image"] == nil {
		t.Fatalf("serialized captcha missing fields: %s", b)
	}
}
