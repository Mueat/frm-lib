package errors

import "sync"

const (
	// success
	OK = 0
	// SystemError
	System = 1
	// ParamsError
	Params = 2
	// ModelNotFound
	ModelNotFound = 3
	// Unauthorized
	Unauthorized = 401
	// Forbidden
	Forbidden = 403
	// Not Found
	NotFound = 404
	// Internal Server Error
	InternalServerError = 500
)

var (
	errorsMu sync.RWMutex
	// Errors 错误码字典。为兼容旧版本保留导出；并发读写请使用 AddErrors/SetError/GetErrorMsg/GetErrors。
	Errors = map[int]string{
		OK:                  "success",
		System:              "SystemError",
		Params:              "ParamsError",
		ModelNotFound:       "ModelNotFound",
		Unauthorized:        "Unauthorized",
		Forbidden:           "Forbidden",
		NotFound:            "Not Found",
		InternalServerError: "Internal Server Error",
	}
)

// GetErrorMsg 获取错误码对应文案；未定义时返回 "UnknownError"。
func GetErrorMsg(code int) string {
	errorsMu.RLock()
	defer errorsMu.RUnlock()
	if msg, ok := Errors[code]; ok {
		return msg
	}
	return "UnknownError"
}

// AddErrors 批量注册/覆盖错误码，并发安全。
func AddErrors(errMap map[int]string) {
	if len(errMap) == 0 {
		return
	}
	errorsMu.Lock()
	defer errorsMu.Unlock()
	if Errors == nil {
		Errors = make(map[int]string, len(errMap))
	}
	for k, v := range errMap {
		Errors[k] = v
	}
}

// SetError 注册/覆盖单个错误码，并发安全。
func SetError(code int, msg string) {
	errorsMu.Lock()
	defer errorsMu.Unlock()
	if Errors == nil {
		Errors = make(map[int]string)
	}
	Errors[code] = msg
}

// GetErrors 返回错误码字典的副本。
func GetErrors() map[int]string {
	errorsMu.RLock()
	defer errorsMu.RUnlock()
	rst := make(map[int]string, len(Errors))
	for k, v := range Errors {
		rst[k] = v
	}
	return rst
}
