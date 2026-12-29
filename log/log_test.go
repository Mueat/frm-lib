package log

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

type captureHook struct {
	messages []string
}

func (h *captureHook) Run(e *zerolog.Event, level zerolog.Level, message string) {
	h.messages = append(h.messages, message)
}

func TestInitHookAndClose(t *testing.T) {
	dir := t.TempDir()
	err := Init(map[string]LogConfig{
		"main": {
			LogPath:  dir,
			LogName:  "app.log",
			LogLevel: int8(zerolog.DebugLevel),
			Default:  true,
		},
	})
	if err != nil {
		t.Fatalf("Init error: %v", err)
	}
	if !Has("main") {
		t.Fatalf("Has(main) = false")
	}
	if Get("main") == nil || Get("missing") == nil {
		t.Fatalf("Get should never return nil")
	}
	Info().Msg("hello")
	hook := &captureHook{}
	Hook("main", hook, false)
	Info().Msg("hooked")
	if len(hook.messages) == 0 || hook.messages[len(hook.messages)-1] != "hooked" {
		t.Fatalf("hook was not invoked: %v", hook.messages)
	}
	if err := Init(map[string]LogConfig{"bad": {LogPath: dir}}); err == nil {
		t.Fatalf("Init with empty LogName should fail")
	}
	if !Has("main") {
		t.Fatalf("existing loggers should be preserved on failed Init")
	}
	if err := Close(); err != nil {
		t.Fatalf("Close error: %v", err)
	}
	if Has("main") {
		t.Fatalf("Has(main) should be false after Close")
	}
	if err := Close(); err != nil {
		t.Fatalf("second Close should be no-op: %v", err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "app.log*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("rotated log file not found: %v, %v", files, err)
	}
	var content []byte
	for _, f := range files {
		b, readErr := os.ReadFile(f)
		if readErr == nil {
			content = append(content, b...)
		}
	}
	if !strings.Contains(string(content), "hooked") {
		t.Fatalf("log content does not contain message: %q", string(content))
	}
}

func TestGetFallback(t *testing.T) {
	if err := Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if l := Get("missing"); l == nil {
		t.Fatalf("Get should fall back to stderr logger")
	}
	if GetConfig("missing") != nil {
		t.Fatalf("GetConfig missing should be nil")
	}
	if Has("missing") {
		t.Fatalf("Has missing should be false")
	}
}
