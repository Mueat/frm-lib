package errors

import (
	stdErrors "errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestErrSemantics(t *testing.T) {
	cause := stdErrors.New("boom")
	e := New(cause)
	if e.Code != System {
		t.Fatalf("New code = %d, want System(%d)", e.Code, System)
	}
	if e.Msg != "boom" || e.Error() == "" {
		t.Fatalf("unexpected err: %+v", e)
	}
	if !stdErrors.Is(e, cause) {
		t.Fatalf("errors.Is should find wrapped cause")
	}
	if e.Unwrap() != cause {
		t.Fatalf("Unwrap mismatch")
	}
	if New(nil).Code != System {
		t.Fatalf("New(nil) should be a System error")
	}
	if c := Code(Params); c.Code != Params || c.Msg != "ParamsError" {
		t.Fatalf("Code(Params) = %+v", c)
	}
	if m := Msg("custom"); m.Code != System || m.Msg != "custom" {
		t.Fatalf("Msg = %+v", m)
	}
}

func TestErrorDictionary(t *testing.T) {
	if got := GetErrorMsg(999999); got != "UnknownError" {
		t.Fatalf("unknown msg = %q", got)
	}
	SetError(9001, "custom")
	if got := GetErrorMsg(9001); got != "custom" {
		t.Fatalf("SetError not reflected: %q", got)
	}
	AddErrors(map[int]string{9002: "two"})
	if got := GetErrorMsg(9002); got != "two" {
		t.Fatalf("AddErrors not reflected: %q", got)
	}
	snapshot := GetErrors()
	snapshot[9001] = "mutated"
	if GetErrorMsg(9001) != "custom" {
		t.Fatalf("GetErrors must return a copy")
	}
}

func TestParseErrorsWithImplicitIotaAndExpressions(t *testing.T) {
	dir := t.TempDir()
	src := `package errors

import "fmt"

var _ = fmt.Sprint

const (
	// success
	OK = 0
	// system error
	System = 1
	// params
	Params
	// iota value
	FromIota = iota
	// negative
	Negative = -1
	// expression
	Sum = System + 10
	// reference
	Ref = Sum
	// shift
	Shifted = 1 << 4
)

// block comment for type
type dummy struct{}
`
	srcPath := filepath.Join(dir, "def.go")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "errors_map.go")
	m, err := ParseErrorsE(srcPath, outPath, "errors")
	if err != nil {
		t.Fatalf("ParseErrorsE error: %v", err)
	}
	// Go 语义：Params 省略值会重复上一个表达式（= 1），因此覆盖 code 1 的文案；
	// Ref = Sum = System + 10 = 11，覆盖 code 11 的文案。
	want := map[int]string{
		0:  "success",
		1:  "params",
		3:  "iota value",
		-1: "negative",
		11: "reference",
		16: "shift",
	}
	for code, msg := range want {
		if m[code] != msg {
			t.Fatalf("map[%d] = %q, want %q (map=%v)", code, m[code], msg, m)
		}
	}
	if _, ok := m[2]; ok {
		t.Fatalf("unexpected code 2 in map: %v", m)
	}
	if _, ok := m[0]; !ok || m[0] == "" {
		t.Fatalf("code 0 should not be overwritten by non-const declarations")
	}
	// 生成文件必须是合法 Go 源码，并正确处理引号/换行。
	generated, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), outPath, generated, parser.ParseComments); err != nil {
		t.Fatalf("generated file invalid: %v\n%s", err, generated)
	}
	if !strings.Contains(string(generated), `"success"`) {
		t.Fatalf("generated content missing message: %s", generated)
	}
}

func TestParseErrorsQuotesAndErrors(t *testing.T) {
	dir := t.TempDir()
	src := `package errors
const (
	// say "hi"
	Quoted = 5
)
`
	srcPath := filepath.Join(dir, "def.go")
	_ = os.WriteFile(srcPath, []byte(src), 0o644)
	outPath := filepath.Join(dir, "nested", "out.go")
	if _, err := ParseErrorsE(srcPath, outPath, "errors"); err != nil {
		t.Fatalf("ParseErrorsE error: %v", err)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), outPath, b, parser.ParseComments); err != nil {
		t.Fatalf("generated file with quotes invalid: %v\n%s", err, b)
	}
	if _, err := ParseErrorsE(filepath.Join(dir, "missing.go"), "", "errors"); err == nil {
		t.Fatalf("missing file should error")
	}
	if _, err := ParseErrorsE(srcPath, "", ""); err == nil {
		t.Fatalf("empty package name should error")
	}
}

func TestWriteErrorsToMD(t *testing.T) {
	dir := t.TempDir()
	SetError(9100, "a|b\nc")
	out := filepath.Join(dir, "dir", "errors.md")
	if err := WriteErrorsToMD(out); err != nil {
		t.Fatalf("WriteErrorsToMD: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `a\|b c`) {
		t.Fatalf("markdown not escaped: %s", b)
	}
}
