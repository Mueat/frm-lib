package errors

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ParseErrors 解析错误定义文件并生成错误码字典文件。
//
// 兼容旧调用签名：读取/生成文件失败或源码无法解析时 panic。
// 需要返回 error 时请使用 ParseErrorsE。
func ParseErrors(filePath, toFilePath, packageName string) map[int]string {
	m, err := ParseErrorsE(filePath, toFilePath, packageName)
	if err != nil {
		panic(err)
	}
	return m
}

// ParseErrorsE 解析错误定义文件并生成错误码字典文件，返回 error 而不 panic。
//
// 支持同一个 const 块中省略值的后续常量、iota、负数、括号表达式、
// 引用同一文件中先前定义的整数常量以及整数算术/移位表达式。
// toFilePath 为空时只解析不写文件。
func ParseErrorsE(filePath, toFilePath, packageName string) (map[int]string, error) {
	if packageName == "" {
		return nil, fmt.Errorf("errors: package name is empty")
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("errors: parse %s: %w", filePath, err)
	}
	errorMap := parseConstErrors(f)
	if toFilePath != "" {
		content := toErrorsGoFileStr(errorMap, packageName)
		if err := writeStrToFile(content, toFilePath); err != nil {
			return nil, fmt.Errorf("errors: write %s: %w", toFilePath, err)
		}
	}
	return errorMap, nil
}

func parseConstErrors(f *ast.File) map[int]string {
	errorMap := make(map[int]string)
	known := make(map[string]constant.Value)

	for _, decl := range f.Decls {
		var declDoc *ast.CommentGroup
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.CONST {
				continue
			}
			declDoc = d.Doc
		default:
			continue
		}
		gd := decl.(*ast.GenDecl)
		var lastValues []ast.Expr
		iotaVal := int64(0)
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				iotaVal++
				continue
			}
			if len(vs.Values) > 0 {
				lastValues = vs.Values
			}
			if len(lastValues) == 0 {
				iotaVal++
				continue
			}
			for i, name := range vs.Names {
				if i >= len(lastValues) {
					break
				}
				val, ok := evalConstExpr(lastValues[i], iotaVal, known)
				if !ok {
					continue
				}
				known[name.Name] = val
				if val.Kind() != constant.Int {
					continue
				}
				intVal, ok := constant.Int64Val(val)
				if !ok || int64(int(intVal)) != intVal {
					continue
				}
				msg := firstComment(vs.Doc, vs.Comment, declDoc)
				if msg == "" {
					msg = "未知错误"
				}
				errorMap[int(intVal)] = msg
			}
			iotaVal++
		}
	}
	return errorMap
}

func evalConstExpr(expr ast.Expr, iotaVal int64, known map[string]constant.Value) (constant.Value, bool) {
	if expr == nil {
		return nil, false
	}
	switch e := expr.(type) {
	case *ast.BasicLit:
		switch e.Kind {
		case token.INT, token.CHAR:
			v := constant.MakeFromLiteral(e.Value, e.Kind, 0)
			if v.Kind() == constant.Unknown {
				return nil, false
			}
			return v, true
		default:
			return nil, false
		}
	case *ast.Ident:
		if e.Name == "iota" {
			return constant.MakeInt64(iotaVal), true
		}
		v, ok := known[e.Name]
		return v, ok
	case *ast.ParenExpr:
		return evalConstExpr(e.X, iotaVal, known)
	case *ast.UnaryExpr:
		x, ok := evalConstExpr(e.X, iotaVal, known)
		if !ok {
			return nil, false
		}
		v := constant.UnaryOp(e.Op, x, 0)
		if v.Kind() == constant.Unknown {
			return nil, false
		}
		return v, true
	case *ast.BinaryExpr:
		x, ok := evalConstExpr(e.X, iotaVal, known)
		if !ok {
			return nil, false
		}
		y, ok := evalConstExpr(e.Y, iotaVal, known)
		if !ok {
			return nil, false
		}
		if e.Op == token.SHL || e.Op == token.SHR {
			shift, ok := constant.Uint64Val(constant.ToInt(y))
			if !ok {
				return nil, false
			}
			v := constant.Shift(constant.ToInt(x), e.Op, uint(shift))
			if v.Kind() == constant.Unknown {
				return nil, false
			}
			return v, true
		}
		v := constant.BinaryOp(x, e.Op, y)
		if v.Kind() == constant.Unknown {
			return nil, false
		}
		return v, true
	default:
		return nil, false
	}
}

func firstComment(groups ...*ast.CommentGroup) string {
	for _, g := range groups {
		if g == nil {
			continue
		}
		for _, c := range g.List {
			text := c.Text
			switch {
			case strings.HasPrefix(text, "//"):
				text = strings.TrimPrefix(text, "//")
			case strings.HasPrefix(text, "/*"):
				text = strings.TrimPrefix(text, "/*")
				text = strings.TrimSuffix(text, "*/")
			}
			for _, line := range strings.Split(text, "\n") {
				line = strings.TrimSpace(line)
				if line != "" {
					return line
				}
			}
		}
	}
	return ""
}

// 将错误map生成为文件字符
func toErrorsGoFileStr(m map[int]string, packageName string) string {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName)
	b.WriteString("var Errors = map[int]string{\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\t%d: %s,\n", k, strconv.Quote(m[k]))
	}
	b.WriteString("}\n")
	return b.String()
}

// 写入文件内容（先写临时文件再重命名，尽量保证不破坏已有文件）
func writeStrToFile(str string, filePath string) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".errors-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.WriteString(str); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, filePath); err != nil {
		// Windows 上目标存在时重命名可能失败，退化为直接覆盖写。
		if werr := os.WriteFile(filePath, []byte(str), 0o644); werr != nil {
			_ = os.Remove(tmpName)
			return werr
		}
		_ = os.Remove(tmpName)
	}
	return nil
}

// 排序（保留函数名以兼容旧代码）
func keysSort(data []int) []int {
	sort.Ints(data)
	return data
}

// 将错误码写入到markdown文件
func WriteErrorsToMD(mdFile string) error {
	errs := GetErrors()
	keys := make([]int, 0, len(errs))
	for k := range errs {
		keys = append(keys, k)
	}
	keys = keysSort(keys)

	var b strings.Builder
	b.WriteString("## Error Code\n")
	b.WriteString("| code | msg |\n")
	b.WriteString("| -- | -- |\n")
	for _, k := range keys {
		msg := strings.ReplaceAll(errs[k], "|", "\\|")
		msg = strings.ReplaceAll(msg, "\n", " ")
		fmt.Fprintf(&b, "| %d | %s |\n", k, msg)
	}
	return writeStrToFile(b.String(), mdFile)
}
