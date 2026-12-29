package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := "name = \"demo\"\n[basic]\nport = 8080\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var conf struct {
		Name  string
		Basic struct {
			Port int
		}
	}
	if err := ParseConfig(path, &conf); err != nil {
		t.Fatalf("ParseConfig error: %v", err)
	}
	if conf.Name != "demo" || conf.Basic.Port != 8080 {
		t.Fatalf("unexpected conf: %+v", conf)
	}
	if err := ParseConfig(filepath.Join(dir, "missing.toml"), &conf); err == nil {
		t.Fatalf("missing file should return error")
	}
}
