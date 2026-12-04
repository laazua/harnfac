# 错误与资源参考

只在改动涉及错误处理、panic、defer、连接/文件/响应体释放、超时或退出流程时读取。

## 1. 错误包装与判断

```go
// 包装上下文，保留原始错误
if err := cfg.Load(); err != nil {
    return fmt.Errorf("load config: %w", err)
}

// 判断用 Is/As，不要比较字符串
if errors.Is(err, os.ErrNotExist) { ... }
var pathErr *fs.PathError
if errors.As(err, &pathErr) { ... }

// 多个独立错误
return errors.Join(err1, err2)
```

- 一个错误只包装一次；每层都加同一句话会让日志噪音化。
- 错误字符串小写、无标点、不换行：`errors.New("connection closed")`。
- 可被调用方判断的错误导出为哨兵值或类型：

```go
var ErrNotFound = errors.New("not found")

type ValidationError struct{ Field string }
func (e *ValidationError) Error() string { return "invalid field: " + e.Field }
```

- 不要 `log` 完又 `return err`（重复处理）；在边界记录一次，或返回给上层。
- 不要用 `err.Error()` 做控制流；不要吞掉错误（`_ = f()` 需要注释说明为什么可忽略）。

## 2. panic / recover

- 可预期错误一律返回 `error`；库代码不 panic。
- `panic` 只用于程序员错误或不可恢复状态；`recover` 只在进程/请求边界使用，记录堆栈后返回 500 或退出。
- `recover` 后不要假装成功；不要把 panic 转成可忽略的 nil。

## 3. defer 与释放

```go
f, err := os.Open(path)
if err != nil { return err }
defer f.Close()

rows, err := db.QueryContext(ctx, q)
if err != nil { return err }
defer rows.Close()
// 必须检查迭代错误
for rows.Next() { ... }
if err := rows.Err(); err != nil { return err }
```

- 循环里 `defer` 会累积到函数返回；把循环体抽成函数，或显式关闭。
- 写文件要可靠时：写临时文件 → `Sync` → `Close` → `Rename`，避免半写状态。
- 创建文件用最小权限（`0600`，目录 `0700`），不要用 `0777`。

## 4. HTTP

客户端：

```go
client := &http.Client{Timeout: 10 * time.Second}
resp, err := client.Do(req)
if err != nil { return err }
defer resp.Body.Close()

// 读取有上限；需要复用连接时排空剩余 body
body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
```

- 不要用 `http.DefaultClient` 发生产请求；为每个下游设置独立超时。
- `resp.Body` 必须关闭，错误路径也一样；4xx/5xx 仍要读取有限内容用于诊断。
- 不要无条件 `defer resp.Body.Close()` 后继续用 body；先读完再关。

服务端：

- 设置 `ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout`、`MaxHeaderBytes`。
- 请求体用 `http.MaxBytesReader` 限流。
- 优雅退出：

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

srv := &http.Server{Addr: addr, Handler: mux}
go func() {
    if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
        // 记录并退出
    }
}()
<-ctx.Done()

shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
if err := srv.Shutdown(shutdownCtx); err != nil { ... }
```

## 5. 数据库与外部调用

- 所有查询带 `Context`，传递请求的 deadline。
- 事务里 `defer tx.Rollback()`，提交成功后 Rollback 返回 `sql.ErrTxDone`，可忽略。
- 重试只用于幂等操作，并设置次数上限、退避和整体 deadline。
- 超时错误用 `errors.Is(err, context.DeadlineExceeded)` 判断，不要匹配文本。

## 6. 退出与清理

- 避免在库代码里 `os.Exit`，它会跳过 defer；把错误返回给 `main`。
- `main` 里统一记录致命错误并设置非零退出码。
- 关闭顺序：先停止接收新请求 → 等待在途任务 → 关闭连接池/文件 → 刷新日志。
