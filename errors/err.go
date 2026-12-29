package errors

import (
	"encoding/json"
	"runtime"
)

type Err struct {
	File  string `json:"file"`
	Func  string `json:"func"`
	Line  int    `json:"line"`
	Code  int    `json:"code"`
	Msg   string `json:"error"`
	cause error
}

func (e *Err) Error() string {
	if e == nil {
		return "<nil>"
	}
	eb, err := json.Marshal(e)
	if err != nil {
		return e.Msg
	}
	return string(eb)
}

// Unwrap 支持标准库 errors.Is/As。
func (e *Err) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// New 将普通 error 包装为带调用位置的 *Err，错误码为 System。
// 传入 nil 时返回错误码 System、消息为 "nil error" 的 *Err。
func New(err error) *Err {
	e := newErr(1)
	if err == nil {
		e.Code = System
		e.Msg = "nil error"
		return e
	}
	e.Code = System
	e.Msg = err.Error()
	e.cause = err
	return e
}

// Code 创建指定错误码的 *Err。
func Code(code int) *Err {
	e := newErr(1)
	e.Code = code
	e.Msg = GetErrorMsg(code)
	return e
}

// Msg 创建错误码为 System、自定义文案的 *Err。
func Msg(msg string) *Err {
	e := newErr(1)
	e.Code = System
	e.Msg = msg
	return e
}

func newErr(skip int) *Err {
	pc, file, line, ok := runtime.Caller(skip + 1)
	e := &Err{}
	if ok {
		e.File = file
		if f := runtime.FuncForPC(pc); f != nil {
			e.Func = f.Name()
		}
		e.Line = line
	}
	return e
}
