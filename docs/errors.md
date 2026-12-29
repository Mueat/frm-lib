# errors

> 包路径为 `github.com/Mueat/frm-lib/errors`，与标准库同名。同时需要标准库时请使用别名，例如 `stdErrors "errors"` / `frmErrors "github.com/Mueat/frm-lib/errors"`。

## 错误码字典

内置错误码：

| 常量 | 值 | 默认文案 |
|---|---|---|
| `OK` | 0 | success |
| `System` | 1 | SystemError |
| `Params` | 2 | ParamsError |
| `ModelNotFound` | 3 | ModelNotFound |
| `Unauthorized` | 401 | Unauthorized |
| `Forbidden` | 403 | Forbidden |
| `NotFound` | 404 | Not Found |
| `InternalServerError` | 500 | Internal Server Error |

字典操作（内部用 `sync.RWMutex` 保护，并发安全）：

```go
func AddErrors(errMap map[int]string) // 批量注册/覆盖
func SetError(code int, msg string)   // 注册/覆盖单个
func GetErrors() map[int]string       // 返回副本
func GetErrorMsg(code int) string     // 未定义返回 "UnknownError"（旧版本拼写为 UnknowError）
```

> `Errors` 变量为兼容旧版本仍然导出；直接读写它不受锁保护，请改用上述函数。

## *Err

```go
type Err struct {
	File string `json:"file"`
	Func string `json:"func"`
	Line int    `json:"line"`
	Code int    `json:"code"`
	Msg  string `json:"error"`
}

func New(err error) *Err   // 包装普通错误，Code=System，Msg=err.Error()，可用 errors.Is/As/Unwrap 取原始错误
func Code(code int) *Err   // 按错误码创建，Msg 取字典文案
func Msg(msg string) *Err  // Code=System，自定义文案
```

- `New(nil)` 不会 panic：返回 `Code=System`、`Msg="nil error"` 的 `*Err`。
- `Err.Unwrap()` 返回被 `New` 包装的原始错误。
- `Err.Error()` 输出包含 file/func/line/code/msg 的 JSON，主要用于日志排查；返回给前端的消息请使用 `Msg` 或 `http.Response.Resp`。
- HTTP 层 `App.Resp(v, err)`：`err == nil` 成功；`err != nil` 始终按错误返回。若 `err.Code == 0` 会改用 `errors.System`，`err.Msg` 为空时取 `GetErrorMsg(code)`。

## 从错误定义文件生成字典

```go
func ParseErrors(filePath, toFilePath, packageName string) map[int]string
func ParseErrorsE(filePath, toFilePath, packageName string) (map[int]string, error)
```

- 推荐使用 `ParseErrorsE`，文件/解析/写入失败返回 `error`；`ParseErrors` 为兼容旧签名，失败时 panic。
- `toFilePath` 为空字符串时只解析、不写文件。
- 支持同一 `const` 块中：
  - 普通整数字面量、负数（`-1`）与括号表达式；
  - 省略值的后续常量（重复上一表达式，符合 Go 语义，后定义会覆盖同一 code 的文案）；
  - `iota`；
  - 引用同一文件中先前定义的整数常量；
  - 整数 `+ - * / % & | ^ &^ << >>` 等常量表达式。
- 只处理 `const` 声明，不会被 import/type/var 等声明覆盖 code 0。
- 文案取常量 Doc 注释 → 行尾注释 → const 块 Doc 注释的第一条非空行；没有注释时为 `未知错误`。
- 生成文件用 `strconv.Quote` 转义消息，先写临时文件再重命名（Windows 下目标已存在时退化为直接覆盖写）。
- 生成文件格式：`package <packageName>\n\nvar Errors = map[int]string{...}`。

示例：

```go
// defs.go
package errors

const (
	// 用户不存在
	UserNotFound = 10001
	// 密码错误
	PasswordWrong = 10002
)

// main 或 go:generate 中执行
m, err := errors.ParseErrorsE("./errors/defs.go", "./errors/errors_map.go", "errors")
```

## 输出 Markdown

```go
func WriteErrorsToMD(mdFile string) error
```

导出当前错误码字典为 Markdown 表格，自动转义 `|` 并把换行替换为空格，目录不存在会自动创建。
