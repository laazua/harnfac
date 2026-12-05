# B14 收尾加固实现报告（T-020 / T-021 / T-022）

## T-020 跨进程锁

- `acquireStateLock(stateDir)`：对 `<plan-dir>/.harnfac/state/orchestrate.lock` 做 `flock(LOCK_EX|LOCK_NB)`。
- `Orchestrate` 与 `ResolveApproval` 共用该锁；冲突返回 `CodeInvalidInput`，CLI 退出 2。
- 进程崩溃/被杀时内核自动释放锁；SIGKILL 测试仍可 resume。
- 测试：持锁时 Orchestrate 失败，释放后成功。

## T-021 退出码细分

- 失败 `4`、超时 `8`、取消 `9`；`0/2/3/5/6/7` 不变。
- 取消不再丢弃结果：`runBatch` 为未启动/取消任务记录 `canceled`，主循环在 ctx 取消后停止后续层级。
- 测试：`sleep 5` + `timeout_seconds: 1` → 8；已取消 context → 9；普通失败仍 4。

## T-022 持久化与 flaky 修复

- `writeFileAtomic`/`writeStatus`：写完 `Sync()`，rename 后对目录 `Sync()`。
- `appendAudit` 每行写后 `fsync`。
- 并发测试去掉总耗时断言，改为从时间戳计算的并发下界/上界（must be 2，must not exceed 2），消除机器负载导致的 flaky。
- 崩溃测试继续验证 SIGKILL 后无终态状态文件、审计存在、resume 重跑。

## 验证

`docs/artifacts/implementation/B14-selfcheck.txt`：gofmt 干净，vet/test/race 全绿。

## 已知限制

- flock 为 Unix 语义；当前项目 runtime 已依赖 Unix 进程组。
- 仅保证单文件持久化与 rename 原子性，不做跨文件事务。
- 锁为非阻塞：并发调用直接报错，不排队。
