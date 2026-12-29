# util / curl / captcha

> 已移除：`util.LdapLogin` / `LdapConfig` 等 LDAP 功能，以及 `weixin` 包（微信、微信支付、小程序）。相关依赖（go-ldap、wechatpay-go）已清理。

## util

### 字符串（util/string.go、url.go）

- `Strpos / Stripos / Strrpos / Strripos`：PHP 风格查找；`Stripos` 支持负 `offset`（不再因负下标 panic）；未找到返回 -1。
- `Strstr(haystack, needle)`：返回从 needle 起始处到结尾的子串（旧版本多减 1，返回错位结果）；needle 为空或未找到返回 `""`。
- `Strripos`、`Substr`、`Strrev`、`ParseStr`、`NumberFormat`、`ChunkSplit`、`Wordwrap`、`Strlen`、`MbStrlen`、`StrRepeat`、`Strtr`、`StrShuffle`、`Trim/Ltrim/Rtrim`、`Explode`、`Chr/Ord`、`Nl2br`、`JSONDecode/JSONEncode`、`Addslashes/Stripslashes`、`Quotemeta`、`Htmlentities/HTMLEntityDecode`、`GenerateNonce`（crypto/rand）、`Snake`、`Camel` 等。
- `Nl2br` 改为 rune 遍历，正确处理 `\r\n`，末尾换行不再越界 panic。
- `Substr`：`start >= len` 返回 `""`；负长度（小于 -1）按 PHP 语义从末尾截断，不再越界。
- `ParseStr`：key 经 URL 解码后全部为空格时不再越界 panic。
- `Rawurldecode` 改用 `url.PathUnescape`，不会把 `+` 当空格；`Rawurlencode` 仍为 RFC3986 风格空格 `%20`。`Base64Encode/Decode`、`Base64URLEncode/Decode` 保留。

### 校验（util/validate.go）

正则已预编译为包级变量：

- `IsMobile`：`^1[3-9]\d{9}$`（旧正则误把 `|` 当可选字符且长度错误）。
- `IsEmail`：大小写不敏感、TLD 2-63 位。
- `IsURL`、`IsQQ`。
- `IsIPV4`：基于 `net.ParseIP` 且要求纯 IPv4（拒绝 `1.2.3.4abc`、`::1` 等）；`IsIP` 支持 IPv4/IPv6。

### 加密 / JWT / PEM（crypt.go、jwt.go、pem.go）

- `Md5/Md5File/Sha1/Sha1File`、`HMAC(h func() hash.Hash, data, key string) string`（Base64URL 输出）。
- `EncryptPassword/DecryptPassword`（bcrypt）。
- `Base64MapEncode/Decode`、`EncryptJWT/DecryptJWT`（HS256）。
- `AesEncrypt/AesDeCrypt/EnAesCode2Base64/DeAesCode2Base64`（AES-CBC + PKCS#7）：
  - 校验 IV 长度、密文非空且为块大小整数倍、填充合法性，错误返回 `error` 而不是 panic；
  - 加密不修改调用方明文字节底层数组；
  - **CBC 不提供完整性认证**，新业务建议直接使用 `DecryptAES256GCM` 或自行使用 AEAD。
- `DecryptAES256GCM`、`EncryptOAEPWithPublicKey`、`EncryptOAEPWithCertificate`、`DecryptOAEP`、`SignSHA256WithRSA`（内部用 sha256.Sum256，不再吞掉 hash 写入错误）。
- `GetJWT(JWTReq{Secret, Expire, UID, Aud, IP, Nbf, Extra})`：`jti` 改为 16 字节 crypto/rand 十六进制（`tk...`），不可预测；`Expire` 为秒数，`Expire<=0` 时 token 立即过期。
- `VerifyJWT(secret, token, aud, ip)`：校验签名（恒定时间比较）、aud、exp（`<= now` 视为过期）、nbf、UID>=1、IP 必须与传入完全一致。token 无 IP 时可传 `""`。
- `DecryptJWT`：先验证 header（`alg`/`typ` 非字符串返回错误不 panic）→ 验签 → 再解码 payload。
- `LoadCertificate/LoadPrivateKey/LoadPublicKey` 及 `...WithPath`：
  - 私钥支持 PKCS8（`PRIVATE KEY`）与 PKCS1（`RSA PRIVATE KEY`）；公钥支持 PKIX（`PUBLIC KEY`）与 PKCS1（`RSA PUBLIC KEY`）。
  - 解析失败的错误信息**不再包含私钥原文**。
  - `GetCertificateSerialNumber`、`IsCertExpired`、`IsCertValid`（起止时间均为闭区间）。

### 文件（file.go）

- `FileExists`：仅 Stat 成功才 true；`IsFile`：存在且非目录。
- `FileSize`：Stat 失败直接返回错误（不会 nil 解引用）。
- `IsReadable/IsWriteable`：使用 `os.Open`/`os.OpenFile` 并立即关闭，不再泄漏 fd，也不依赖 `syscall`。
- `Copy`：目标使用 `O_WRONLY|O_CREATE|O_TRUNC`，覆盖短内容不残留旧尾部。
- `Touch`：文件已存在时用 `os.Chtimes` 更新 mtime；不存在时创建空文件。
- `SaveUploadedFile(file, dst)`：校验 nil/空目标；`MkdirAll(dirname, 0755)`；以 0644 创建/截断目标。**不会**替调用方校验路径穿越，请确保 `dst` 由可信路径 + 安全文件名组成。
- `Pathinfo`、`Stat`、`FilePutContents`、`FileGetContents`、`Unlink/Delete`、`Rename`、`Mkdir`、`Getcwd`、`Realpath`、`Basename`、`Chmod/Chown`、`Fclose`、`Filemtime`、`Fgetcsv`、`Glob` 保留。

### 网络 / 时间 / 数学 / 其他

- `GetServerIP()`：加锁缓存第一个非回环、非链路本地 IPv4；`InterfaceAddrs` 失败返回 `""` 不再 panic。导出的 `ServerIP` 仅为兼容保留，请使用 `GetServerIP()`。
- `GetGID()` 解析失败返回 0；`IP2long` 对非法/IPv6 返回 0；`Gethostbyaddr` 空结果不越界；`Gethostbyname(l)` 保留。
- `Time()` 秒时间戳、`MicroTime()` 毫秒、`Strtotime(format, str)` 使用 **time.Local** 解析（与 `Date` 本地时区一致）、`Date(format, ts)`、`Sleep/Usleep`。
- `Rand(min,max)` 使用全局 `math/rand`（并发安全，非加密用途）；`Round` 用 `math.Round`（.5 向远离零方向，与 PHP 一致）；`Abs/Floor/Ceil/Pi/Max/Min`、进制转换、`IsNan` 保留。
- `Unpack(order, data)` 返回 `[]byte(data)`（旧版本恒返回 nil）；`Pack` 保留。
- `VersionCompare`：版本段为空（如 `1.`、`1..2`）不再越界 panic；运算符不变。
- `Putenv("A=B=C")` 只按第一个 `=` 拆分，非法输入返回 error 而非 panic。
- `IsNumeric("   ")` 返回 false（不再越界）；`Empty`、`Ternary`、`Uniqid`、`Echo`、`Exit/Die`、`MemoryGetUsage`、`ZipOpen` 保留。
- `ArrayReverse` 不再修改入参（返回新切片）；`InArray` 对非 slice/array/map 返回 false（不再 panic）；其余 PHP 风格数组函数保留。
- `ParseRouterFile`（ast.go）：注解缺少参数（如单独的 `// @api`、`// @get`）不再越界 panic，只是忽略该函数；已移除不可达代码（`go vet` 通过）。

## curl

```go
c := curl.New(curl.Opts{
	ConnectTimeout: 3,   // 秒
	Timeout:        60,  // 秒
	UserAgent:      "my-app",
	Retry:          2,   // 失败后最多再重试 2 次（总共最多 3 次尝试）
	BeforeRequestFun: func(cl *http.Client, req *http.Request) {},
})
resp, err := c.Do(http.MethodGet, "https://example.com/api", map[string]string{"q": "1"}, nil)
```

- 支持 `GET`、`POST`、`PUT`、`DELETE`，以及 `PATCH`/`HEAD`/`OPTIONS` 等通用方法（旧版本对未知方法静默返回 `nil, nil`）。
- **Retry 语义**（已修复）：`Retry` 是“重试次数”，总尝试次数 = `Retry + 1`；每次 `Do` 开头重置 `Tried`，所以复用同一个 `Client` 不会耗尽重试。网络错误或 HTTP 5xx 会重试；重试前会关闭上一次响应体。
- 同一 `Client` 的 `Do` 调用通过内部互斥锁串行化（底层 go-httpclient 的 WithHeaders 会修改自身状态）；需要高并发时请为每个 goroutine 创建独立 Client 或使用连接池化的 `net/http`。
- 请求体编码：
  - JSON（`Content-Type` 包含 `application/json`）：POST/PUT 用 `PostJson/PutJson`，其他方法用 JSON 序列化。
  - 非 JSON POST：仅接受 `url.Values`、`map[string]string`、`map[string][]string`、`map[string]interface{}` 或 nil；其他类型返回 error（旧版本 panic）。
  - PUT 非 JSON：`[]byte`/`string`/`io.Reader` 原样发送，map 按表单编码，其余按 JSON 序列化。
  - GET/DELETE：`data` 必须为上述 map/url.Values/nil 之一，作为 query 参数；不支持的类型返回 error。
- `BindResponse(resp, bindData)`：仅接受 2xx；最多读取 32 MiB（超出返回 error）；按 JSON 解码并关闭 body；`resp == nil` 返回 error。非 JSON 响应请直接读取 `resp.Body`。

## captcha

```go
func InitCaptcha(fontFile string) error
func GetCaptchaE(w int, h int) (Captcha, error) // 推荐
func GetCaptcha(w int, h int) Captcha           // 兼容旧签名；出错返回零值
type Captcha struct {
	ID    string `json:"captcha_id"`
	Code  string `json:"-"` // 正确答案，不会 JSON 序列化；请服务端保存（如 Redis）用于校验
	Image string `json:"image"` // data:image/png;base64,...
}
```

- `InitCaptcha` 校验字体文件存在并加载（`SetFont` 错误会返回），可重复调用；未初始化时 `GetCaptchaE` 返回 error（`GetCaptcha` 返回零值，不再 panic）。
- 全局 captcha 实例加互斥锁，多个并发 `GetCaptchaE` 调用安全。
- 验证码答案使用 `crypto/rand` 生成 4 位，字符集为去除了易混淆字符（`0`、`O`、`1`、`I` 等）的 `23456789ABCDEFGHJKLMNPQRSTUVWXYZ`；ID 为 16 字节随机数的十六进制（32 字符）。
- `Code` 的 JSON tag 为 `-`，避免误把答案返回前端；使用 `ID` 关联服务端存储，校验时与 `Code` 比较。
- 字体/随机数/PNG 编码失败都会返回 error，不再被忽略。
