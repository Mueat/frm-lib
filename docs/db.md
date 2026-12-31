# db（仅 MySQL）

> SQLite 支持已移除（`db/sqlite.go` 与 `SqliteConfig`/`ConnectSqlite`/`GetSqlite` 不再存在）。

数据库层基于 GORM，全局连接表由 `sync.RWMutex` 保护，**不做实例化对象**。

## MysqlConfig

| 字段 | 说明 | 默认值 |
|---|---|---|
| `Host` | `host:port` | 必填 |
| `Username` | 用户名 | 必填 |
| `Password` | 密码（通过驱动 Config 传递，可包含特殊字符） | - |
| `DBName` | 数据库名 | 必填 |
| `Charset` | 字符集 | `utf8mb4` |
| `Location` | 时区名，如 `Asia/Shanghai` | `Local` |
| `MaxOpen` | 最大打开连接数 | 100 |
| `MaxIdle` | 最大空闲连接数 | 10（且不超过 MaxOpen） |
| `ConnMaxLifetime` | 连接最长存活时间（秒） | 3600 |
| `SlowThreshold` | 慢 SQL 阈值（毫秒） | 200 |
| `LogLevel` | GORM logger 级别：1 Silent、2 Error、3 Warn、4 Info；0 默认 Warn | 3 |
| `Default` | 是否默认连接（`GetMySql("")` 返回它） | false |
| `ConnectTimeout` | 连接超时（秒） | 5 |
| `ReadTimeout` | 读超时（秒） | 30 |
| `WriteTimeout` | 写超时（秒） | 30 |
| `InterpolateParams` | 是否由驱动在客户端插值 SQL 占位符（透传 go-sql-driver `mysql.Config.InterpolateParams`）；TOML 可写 `interpolateParams = true`（key 大小写不敏感） | false |

> `InterpolateParams=true` 可减少预编译语句的往返开销，但不兼容 `multiStatements` 及部分不安全 collation；请按 go-sql-driver 的要求和业务场景选择，默认保持 `false`。
>
> `Charset` 通过 go-sql-driver v1.11 的 `mysql.Charset(charset, "")` 选项设置（连接时执行 `SET NAMES <charset>`），不要写入 `Config.Params["charset"]`（会被驱动拼成 `SET charset = ...`）。

## 连接生命周期

```go
func ConnectMysql(confs map[string]MysqlConfig) error
func CloseMysql() error
func GetMySql(name string) *gorm.DB       // name=="" 返回 Default 连接
func GetDefaultMysql() *gorm.DB
func GetMysqlConfig(name string) MysqlConfig
func GetMysqlConfigs() map[string]MysqlConfig // 副本
func IsMysqlConnected(name string) bool
```

- `ConnectMysql` 可重复调用：先创建并 `Ping` 全部新连接；全部成功后加锁替换配置与连接表，再关闭旧连接；任一失败返回 `error`，关闭本次已创建的新连接并**保留原连接**。
- `ConnectMysql` 不再 `log.Fatal`/`panic`；校验失败（空 map、Host/Username/DBName 为空、非法 Location 等）返回错误。
- 底层使用 `go-sql-driver/mysql` 的 Config + `NewConnector` + `sql.OpenDB`，避免密码中 `:`、`/`、`?` 等字符破坏 DSN。
- `GetMySql("name")` 显式名称不存在时返回 `nil`，**不再静默回退到默认连接**；请判空。
- 多个 `Default=true` 时返回哪一个不确定，建议只配置一个默认连接。
- `CloseMysql` 关闭并清空全部连接与配置，可重复调用；之后 `GetMySql` 返回 `nil`。

## GORM 模型与分页

```go
type Model struct { ID uint; CreatedAt time.Time; UpdatedAt time.Time }
type DeletedModel struct { Model; DeletedAt gorm.DeletedAt }
type Pagination struct {
	Total       int64       `json:"total"`
	CurrentPage int         `json:"current_page"`
	PerPage     int         `json:"per_page"`
	NextPage    int         `json:"next_page"`
	PrePage     int         `json:"pre_page"` // 兼容旧字段名
	Data        interface{} `json:"data"`
}

type PageResult[T any] struct {
	Total       int64 `json:"total"`
	CurrentPage int   `json:"current_page"`
	PerPage     int   `json:"per_page"`
	NextPage    int   `json:"next_page"`
	PrePage     int   `json:"pre_page"` // 兼容旧字段名
	Data        []T   `json:"data"`
}
```

### Paginate（旧版，Deprecated）

```go
func Paginate(db *gorm.DB, data interface{}, args ...int) (*Pagination, error)
```

- 第 1 个可选参数为页码（默认 1，<=0 按 1）；第 2 个为每页条数（默认 20，<=0 按 20），最大 `MaxPaginatePerPage = 1000`，超出会截断为 1000。
- 先执行 `Count`；当 `offset < total` 时才执行 `Offset().Limit().Find(data)`。页码超出范围时不执行 Find，`data` 保持调用方传入的原值（建议传空切片）。
- `args` 可为空，不再出现旧版本 `args[0]` 越界 panic；`db == nil` 返回 error。
- **`Select` 与总数统计已修复**：GORM 原生 `Count` 在查询带单个 `Select` 列时会生成 `COUNT(column)`（忽略该列为 NULL 的行），导致总数偏小；`Paginate` 现在统计时固定使用 `COUNT(*)`，不受 `Select("xxx")` 影响，同时 Find 仍保留调用方的 `Select` 列。
- **Distinct / GROUP BY**：查询带 `Distinct`、`Select("DISTINCT ...")` 或 `GROUP BY` 时，总数通过子查询 `SELECT count(*) FROM (原查询去掉 ORDER BY/LIMIT/OFFSET) AS _frm_paginate_count` 统计，即按去重/分组后的结果集计数。
- 调用方已附加的 `Limit/Offset` 会在统计与取数前被清除，由分页参数统一控制；仍建议传入干净的查询，不要依赖该行为。
- 不会自动排序，请自行 `Order`。
- 该结构体 `Data` 为 `interface{}`，仅为兼容保留并已标记 Deprecated，新代码请使用泛型版本。

```go
var users []User
page, err := db.Paginate(db.GetMySql("").Model(&User{}).Where("status = ?", 1), &users, 1, 20)
```

### PaginateG（泛型，推荐）

```go
func PaginateG[T any](db *gorm.DB, args ...int) (*PageResult[T], error)
```

- 用法与 `Paginate` 相同，但**不需要传结果指针**，返回 `*PageResult[T]`，`Data` 为强类型 `[]T`：

```go
type User struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

page, err := db.PaginateG[User](
	db.GetMySql("").Model(&User{}).Select("id, name").Where("status = ?", 1).Order("id DESC"),
	1, 20,
)
if err != nil {
	return err
}
for _, u := range page.Data { // u 的类型是 User，无需类型断言
	_ = u.Name
}
```

- 分页参数、`MaxPaginatePerPage`、Select/COUNT、Distinct/GROUP BY 子查询统计、越界不执行 Find 的语义均与 `Paginate` 相同。
- 空结果或页码越界时 `Data` 为**非 nil 空切片**，JSON 输出 `"data":[]` 而不是 `null`。
- 使用泛型时必须显式指定类型参数（如 `PaginateG[User]`）；`T` 可以是值类型或指针类型（如 `*User`）。
- 示例中只选 `id, name` 时，`User` 的其他字段保持零值。

### QueryDate

```go
func QueryDate(db *gorm.DB, fieldName string, query string) *gorm.DB
```

- `query` 逗号分隔：
  - `date,YYYY-MM-DD,YYYY-MM-DD`：闭区间；起始/结束任一端可留空；结束日期按 `< 次日 00:00` 处理，时间解析统一使用 `time.Local`。
  - `quarter,1,4`：`QUARTER(field) IN (1,4)`，仅 MySQL，季度值限 1-4。
- 解析失败、未知类型返回的 `*gorm.DB.Error` 非 nil（旧版本是写反条件：合法日期不生效、非法日期反而生效）。
- `fieldName` 必须是 `column` 或 `table.column` 形式的合法标识符（字母/下划线开头，仅字母数字下划线），会自动加反引号；非法列名返回 Error，防止 SQL 注入。
- 空 query 直接返回原 db。

```go
q := db.QueryDate(gormDB.Model(&Order{}), "created_at", "date,2026-12-01,2026-12-31")
if q.Error != nil { /* 参数错误 */ }
```

## 自定义数据类型

均实现 `driver.Valuer` / `sql.Scanner` / JSON 编解码。

### DataTypeJson

```go
type DataTypeJson struct { json.RawMessage }
```

- 空值（nil/空字节）→ SQL NULL / JSON `null`。
- 非空值必须为合法 JSON，`Value()` 返回 JSON 文本（旧版本条件写反会把非空值存成 NULL，已修复）。
- `Scan(nil)` 安全置空；非法 JSON 返回 error。
- `UnmarshalTo(v)` 将内部 JSON 解码到目标结构；空值返回 error。
- `GormDataType()` 返回 `"string"`（MySQL 中按文本列存储）。

### DataTypeNumbers

```go
type DataTypeNumbers struct { V []int64 }
```

- 空切片 → SQL NULL / JSON `null`。
- `Value()` 输出逗号分隔字符串（如 `1,2,3`）。
- `Scan` 支持 NULL、空串、逗号分隔（`1,2,3`）以及 JSON 数组（`[1,2,3]`）；非法数字返回 error（旧版本静默丢弃）。
- `MarshalJSON` 输出 JSON 数组；`UnmarshalJSON` 接受 `[1,2,3]` 或 `null`。

### DataTypeDate / DataTypeDateStamp

```go
type DataTypeDate struct{ *time.Time }        // JSON: "YYYY-MM-DD"，GORM 类型 date
type DataTypeDateStamp struct{ *time.Time }   // JSON: "YYYY-MM-DD HH:MM:SS"，GORM 类型 timestamp
```

- nil/零值 → SQL NULL / JSON `null`。
- `Scan` 支持 `time.Time`、`*time.Time`、字符串/字节（兼容 `YYYY-MM-DD`、`YYYY-MM-DD HH:MM:SS`、RFC3339 等）。
- `UnmarshalJSON` 支持上述字符串以及 JSON `null`/`""`；无效字符串返回 error。旧版本对零值调用 `UnmarshalJSON` 会 nil 指针 panic，已修复。
- 不建议直接解引用 `Time`；用 `IsNil()` 或判空。

## 测试

`db` 包包含 `datatype_test.go`、`model_test.go`、`mysql_test.go`，使用 `go-sqlmock` 验证连接生命周期、QueryDate/Paginate 的 SQL 与边界；无需真实 MySQL 即可运行。
