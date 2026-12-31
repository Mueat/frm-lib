package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Mueat/frm-lib/db"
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

func TestParseConfigMysqlInterpolateParams(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `[mysql.main]
Host = "127.0.0.1:3306"
Username = "u"
DBName = "d"
interpolateParams = true
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var conf struct {
		Mysql map[string]db.MysqlConfig
	}
	if err := ParseConfig(path, &conf); err != nil {
		t.Fatalf("ParseConfig error: %v", err)
	}
	mysqlConf, ok := conf.Mysql["main"]
	if !ok {
		t.Fatalf("mysql.main not decoded: %+v", conf)
	}
	if !mysqlConf.InterpolateParams {
		t.Fatalf("interpolateParams = true was not decoded into MysqlConfig.InterpolateParams: %+v", mysqlConf)
	}
}
