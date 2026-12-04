# 测试参考

只在新增/修改测试、fuzz、benchmark、race 或依赖安全检查时读取。

## 1. 表驱动测试

```go
func TestParseName(t *testing.T) {
    t.Parallel()
    tests := []struct {
        name    string
        input   string
        want    string
        wantErr error
    }{
        {"ok", " alice ", "alice", nil},
        {"empty", "", "", ErrInvalidName},
        {"too long", strings.Repeat("a", 65), "", ErrInvalidName},
    }
    for _, tt := range tests {
        tt := tt // Go 1.22 之前
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()
            got, err := parseName(tt.input)
            if !errors.Is(err, tt.wantErr) {
                t.Fatalf("parseName(%q) error = %v, want %v", tt.input, err, tt.wantErr)
            }
            if got != tt.want {
                t.Fatalf("parseName(%q) = %q, want %q", tt.input, got, tt.want)
            }
        })
    }
}
```

- 失败信息必须包含输入和期望值，否则排查成本高。
- 用 `errors.Is` 判断错误；不要依赖错误字符串。
- 一个测试只验证一个行为；复杂场景拆子测试。

## 2. 生命周期

- 临时文件/目录用 `t.TempDir()`，自动清理。
- 资源清理用 `t.Cleanup`，比 defer 更适合子测试和并行测试。
- 需要真实网络/数据库时优先 `httptest.Server` 和容器化测试；单元测试不要依赖公网。
- 时间相关逻辑注入 `Clock`/`now func() time.Time`，不要 `time.Sleep` 等待。

## 3. HTTP 测试

```go
srv := httptest.NewServer(handler)
defer srv.Close()

resp, err := http.Get(srv.URL + "/health")
if err != nil { t.Fatal(err) }
defer resp.Body.Close()

if resp.StatusCode != http.StatusOK {
    t.Fatalf("status = %d, want 200", resp.StatusCode)
}
```

- 覆盖：正常路径、边界值、非法输入、下游超时/5xx、权限不足。
- 断言响应体用解码后的结构，不要比较整段 JSON 字符串（字段顺序不稳定）。

## 4. fuzz

解析器、协议、路径处理等输入空间大的函数值得加 fuzz：

```go
func FuzzParse(f *testing.F) {
    f.Add("a=1")
    f.Fuzz(func(t *testing.T, s string) {
        _, _ = Parse(s) // 目标：不 panic、不无限循环
    })
}
```

运行：`go test -fuzz=FuzzParse -fuzztime=30s ./...`。

## 5. benchmark

```go
func BenchmarkEncode(b *testing.B) {
    b.ReportAllocs()
    for i := 0; i < b.N; i++ {
        _ = Encode(payload)
    }
}
```

- 基准测试只比较同一台机器、同一份数据的相对结果。
- 优化前先有 benchmark 或 profile，不要凭感觉改。

## 6. 命令与门禁

```sh
gofmt -l .
go vet ./...
go test -race -count=1 ./...
go test -cover ./...          # 覆盖率是参考，不是目标
go test -run TestX -v ./pkg   # 定位单个失败
govulncheck ./...
go mod tidy && git diff --exit-code go.mod go.sum  # 确认依赖无漂移
```

- 提交前至少跑 `gofmt`、`go vet`、`go test -race`。
- 修复 bug 先写能复现失败的测试，再改实现。
- 测试通过但依赖有已知漏洞时，升级或记录风险，不要静默忽略。
