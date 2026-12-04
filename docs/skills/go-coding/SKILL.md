---
name: go-coding
description: 编写、修改或审查 Go 代码时使用。提供安全编码、并发、错误处理、资源管理、测试和 API 设计的硬性规则；详细内容按需从 references/ 加载。
---

# Go Coding

目标：交付可读、可测、默认安全的 Go 代码。先读现有代码，沿用项目的分层、命名、错误和测试风格，再动手。

## 按需加载

只读与当前改动相关的参考文件，不要一次全部加载：

| 改动涉及 | 读取 |
| --- | --- |
| 外部输入、SQL、命令执行、文件路径、网络、认证、加密、密钥 | `references/security.md` |
| goroutine、channel、sync、context、共享状态、后台任务 | `references/concurrency.md` |
| 错误处理、panic、defer、文件/连接/响应体释放、超时、优雅退出 | `references/errors-and-resources.md` |
| 新增或修改测试、fuzz、benchmark、race、依赖漏洞 | `references/testing.md` |
| 包/接口/API 设计、命名、日志、兼容性 | `references/style-and-api.md` |

## 工作流

1. 确认 `go.mod` 的 Go 版本和项目约定（lint 配置、错误包装方式、日志库、测试风格）。
2. 找到所有调用方和受影响的测试；改共享函数前先搜索调用点，修根因，不在调用方逐个打补丁。
3. 按下面的硬性规则实现；命中上表任一领域时，先读对应参考再写代码。
4. 验证（在仓库根目录执行，按项目实际工具调整）：

   ```sh
   gofmt -l .
   go vet ./...
   go test -race ./...
   staticcheck ./...      # 项目已使用时
   govulncheck ./...      # 涉及依赖或安全改动时
   ```

   没跑过测试就不要声称完成；报告实际执行的命令和结果。

## 硬性规则

**安全**

- 所有外部输入（HTTP、CLI、文件、环境变量、消息）在边界校验：类型、长度、范围、白名单；拒绝而不是猜测。
- SQL 只用参数占位符，禁止字符串拼接查询。
- 不把用户输入拼进 shell；必须调用外部命令时用 `exec.CommandContext` 加独立参数。
- 文件路径 `filepath.Clean` 后校验仍在允许的根目录内，不要信任 `..`。
- 安全场景的随机数用 `crypto/rand`；比较密钥/令牌用 `crypto/subtle.ConstantTimeCompare`。
- 不记录、不返回密钥、令牌、密码和完整 PII；对外错误不泄露内部细节。

**并发**

- 每个 goroutine 都要有明确退出路径；用 `context.Context` 取消，禁止无人等待的裸 `go func()`。
- `context.Context` 作为第一个参数，不存进 struct；不要传 `nil`。
- 共享状态用 channel 或 `sync` 保护；map 并发读写必须加锁；用 `-race` 验证。
- 启动 goroutine 时显式传参，不要在循环里捕获循环变量地址。

**错误与资源**

- 错误包装上下文：`fmt.Errorf("load config: %w", err)`；判断用 `errors.Is/As`，不要比较错误字符串。
- 不用 `panic` 处理可预期错误；库代码不 panic（初始化致命错误除外）。
- `defer` 关闭文件、`resp.Body`、`rows`、`ticker`；错误路径也要释放资源。
- 网络客户端和服务端都要设置超时；不要用无超时的 `http.Client` / `http.Server`。

**质量**

- 接口由使用方定义，保持小（1–2 个方法）；不要为 mock 预建接口。
- 导出的标识符有文档注释；可判断的错误用 `var ErrX = errors.New(...)` 暴露。
- 不为几行代码引入新依赖；优先标准库和项目已有依赖。
- 新增非平凡逻辑（分支、循环、解析、金额、安全）配一个表驱动测试或最小自检。
