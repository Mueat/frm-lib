package http

import (
	"net/http"

	"github.com/Mueat/frm-lib/errors"
	"github.com/gin-gonic/gin"
)

type Response struct {
	Ctx        *gin.Context
	StatusCode int
}

type ApiResponse struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data"`
}

func (r *Response) statusCode() int {
	if r.StatusCode > 0 {
		return r.StatusCode
	}
	return http.StatusOK
}

func (r *Response) Status(code int) *Response {
	r.StatusCode = code
	return r
}

func (r *Response) Send(str string) {
	r.Ctx.String(r.statusCode(), str)
}

func (r *Response) Json(v interface{}) {
	r.Ctx.PureJSON(r.statusCode(), v)
}

func (r *Response) HTML(code int, name string, obj interface{}) {
	r.Ctx.HTML(code, name, obj)
}

// Resp 根据 err 输出成功或错误响应。err 非 nil 时始终按错误返回：
// 若 Code 为 0 则使用 errors.System，Msg 为空时使用错误码对应文案。
func (r *Response) Resp(v interface{}, err *errors.Err) {
	if err == nil {
		r.Success(v)
		return
	}
	code := err.Code
	if code == errors.OK {
		code = errors.System
	}
	msg := err.Msg
	if msg == "" {
		msg = errors.GetErrorMsg(code)
	}
	r.Error(code, msg)
}

func (r *Response) Success(v interface{}) {
	apiResp := ApiResponse{
		Code: 0,
		Msg:  "success",
		Data: v,
	}
	r.Json(apiResp)
}

func (r *Response) Error(code int, msg string) {
	apiResp := ApiResponse{
		Code: code,
		Msg:  msg,
		Data: nil,
	}
	r.Json(apiResp)
}

// Abort
func (r *Response) Abort() {
	r.Ctx.Abort()
}

func (r *Response) AbortWithStatus(code int) {
	r.Ctx.AbortWithStatus(code)
}
