# 并发参考

只在改动涉及 goroutine、channel、`sync`、`context` 或共享状态时读取。

## 1. 所有权与退出

每个 goroutine 都要回答：谁启动、何时退出、错误怎么返回。没有退出路径的 goroutine 就是泄漏。

```go
ctx, cancel := context.WithCancel(ctx)
defer cancel()

g, ctx := errgroup.WithContext(ctx)
for _, item := range items {
    item := item // Go 1.22 之前必须；新版本可省略
    g.Go(func() error {
        return process(ctx, item)
    })
}
if err := g.Wait(); err != nil { return err }
```

- 不要为每个请求无上限地起 goroutine；用固定大小 worker pool 或信号量限制并发。
- 后台任务（ticker、watcher）必须监听 `ctx.Done()` 并停止。
- `time.Ticker` 用完 `Stop()`；`time.After` 在热循环里会累积定时器，改用 `Ticker` 或 `Timer.Reset`。

## 2. context

- 第一个参数，命名为 `ctx`；不要存进 struct，不要传 `nil`。
- 只用于取消、截止时间和请求域数据；不要把可选参数塞进 context。
- 下游调用必须传递同一个 ctx，不要用 `context.Background()` 截断取消链。
- 设置截止时间用 `context.WithTimeout`，并在 `defer` 里 `cancel()`，即使提前返回。

## 3. channel

- 由发送方关闭 channel；接收方不关闭。不要关闭仍有发送者的 channel。
- 不要向 `nil` channel 发送或关闭；读 `nil` channel 会永久阻塞，可用来禁用某个分支。
- 缓冲大小要有依据；无缓冲用于同步交接，有缓冲用于削峰并配合背压。
- 用 `select` 同时处理结果、错误和 `ctx.Done()`：

```go
select {
case res := <-ch:
    return res, nil
case <-ctx.Done():
    return zero, ctx.Err()
}
```

## 4. 共享状态

- map 不支持并发读写；用 `sync.RWMutex` 或 `sync.Map`（仅适合读多写少且键集合稳定的场景）。
- 锁的临界区只包住共享数据，不要把 I/O、RPC 或回调放在锁内。
- 含 `sync.Mutex` 的 struct 不要按值复制；方法用指针接收者。
- 简单计数用 `atomic.Int64`，但复合不变量仍需锁。
- 初始化用 `sync.Once`，不要用 `init` 做可变全局状态。

```go
type cache struct {
    mu sync.RWMutex
    m  map[string]entry
}

func (c *cache) Get(k string) (entry, bool) {
    c.mu.RLock()
    defer c.mu.RUnlock()
    v, ok := c.m[k]
    return v, ok
}
```

## 5. 常见错误

- 在循环里捕获循环变量（Go 1.22 之前）。
- `wg.Add` 在 `go` 之后调用，导致 `Wait` 提前返回。
- 忘记 `defer cancel()`，泄漏 timer 和子 context。
- 用 `time.Sleep` 等待异步结果，测试不稳定；用 channel 或 `sync.WaitGroup`。
- 多个 goroutine 同时写同一个 error 变量；用 `errgroup` 或 channel 汇总。
- 关闭 channel 后仍发送，触发 panic。

## 6. 验证

- 所有并发改动至少跑 `go test -race ./...`。
- 测试里用 `t.Parallel()` 暴露共享状态问题；用 `goleak`（项目已使用时）检查 goroutine 泄漏。
- 压测或 benchmark 时观察 goroutine 数和内存是否随请求量线性增长。
