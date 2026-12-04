# 安全编码参考

只在改动涉及外部输入、数据访问、命令执行、网络、认证或加密时读取。

## 1. 信任边界

所有进入系统的数据都不可信：HTTP 参数/头/Cookie、CLI 参数、环境变量、文件、消息队列、第三方 API 响应、数据库中的历史脏数据。

校验顺序：解析 → 长度上限 → 格式/白名单 → 业务范围。错误信息不要回显原始输入。

```go
const maxName = 64

func parseName(raw string) (string, error) {
    name := strings.TrimSpace(raw)
    if name == "" || len(name) > maxName {
        return "", ErrInvalidName
    }
    if !validName.MatchString(name) { // 用白名单，而不是黑名单
        return "", ErrInvalidName
    }
    return name, nil
}
```

请求体先限流再解码，避免内存耗尽：

```go
r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
dec := json.NewDecoder(r.Body)
dec.DisallowUnknownFields()
if err := dec.Decode(&req); err != nil { ... }
```

## 2. SQL

只用占位符；表名/列名无法参数化时，必须与代码中的固定白名单比对。

```go
// 好
row := db.QueryRowContext(ctx, `SELECT id, name FROM users WHERE email = ?`, email)

// 坏：拼接
q := "SELECT * FROM users WHERE email = '" + email + "'"

// 动态排序：白名单映射，绝不直接拼输入
order, ok := map[string]string{"name": "name", "created": "created_at"}[req.Sort]
if !ok { return ErrInvalidSort }
q := "SELECT id FROM users ORDER BY " + order
```

## 3. 命令执行

不要经过 shell。需要管道时显式使用两个 `exec.Command` 并连接 `Stdin/Stdout`。

```go
cmd := exec.CommandContext(ctx, "git", "log", "--oneline", "-n", "10")
out, err := cmd.Output()
```

禁止 `sh -c "..."` 拼接用户输入。必须使用 shell 特性时，参数逐项白名单校验并记录原因。

## 4. 文件路径

```go
func resolve(root, name string) (string, error) {
    p := filepath.Join(root, filepath.Clean("/"+name)) // 去掉 .. 和绝对路径
    rel, err := filepath.Rel(root, p)
    if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
        return "", ErrInvalidPath
    }
    return p, nil
}
```

上传文件还要限制大小、扩展名和内容类型；解压时校验每个条目的目标路径（zip slip）。

## 5. 网络与 SSRF

- 出站请求的目标来自用户时，用主机白名单，并在解析后校验 IP，拒绝环回、私网、链路本地地址。
- 默认不跟随重定向，或对每一跳重新校验。
- 客户端设置 `Timeout`；服务端设置 `ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout` 和 `MaxHeaderBytes`。

```go
srv := &http.Server{
    Addr:              ":8080",
    Handler:           mux,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       15 * time.Second,
    WriteTimeout:      15 * time.Second,
    IdleTimeout:       60 * time.Second,
}
```

## 6. 加密与密钥

- 随机数：`crypto/rand`，不要用 `math/rand` 生成令牌、盐、密钥。
- 密码：`bcrypt` / `argon2id`，不要用 SHA-256 直接存密码。
- 比较：`subtle.ConstantTimeCompare`，不要用 `==` 比较令牌。
- TLS：不要 `InsecureSkipVerify: true`；最低版本按项目要求设置，默认不要降级。
- 密钥从环境变量或密钥管理服务读取，禁止硬编码和提交到仓库。

```go
buf := make([]byte, 32)
if _, err := rand.Read(buf); err != nil { return "", err }
token := base64.RawURLEncoding.EncodeToString(buf)

if subtle.ConstantTimeCompare(got, want) != 1 { return ErrUnauthorized }
```

## 7. 输出与日志

- HTML 用 `html/template` 自动转义，不要 `text/template` 拼 HTML。
- 日志用结构化字段，敏感字段统一脱敏；不要打印整个请求体、头或配置。
- 对外错误用稳定文案和错误码，内部细节只进日志。

## 8. 依赖与整数

- 新依赖先确认维护状态和许可证；提交前跑 `govulncheck ./...` 和 `go mod tidy`。
- 外部数值转 `int` 前检查范围（`math.MaxInt` / `math.MinInt`），避免溢出；金额用整数最小单位或 `decimal`，不要用 `float64`。
- 反序列化第三方数据时限制深度/大小，避免递归结构和超大切片。
