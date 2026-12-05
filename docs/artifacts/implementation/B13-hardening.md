# B13 Runtime 加固实现报告（T-017 / T-018 / T-019）

## T-017 workspace 保留上限

- `workspace.Manager` 新增 `keep` 与 `NewWithRetention(base, keep)`；`New` 默认 `DefaultKeep=10`。
- 每次 `Prepare` 成功后按 `project/task` 清理最旧目录，始终保留当前 workspace；`keep<=0` 关闭清理。
- 清理失败按 best-effort 忽略，不影响本次运行；删除复用 `Cleanup`（含 base 越界保护与 worktree 处理）。
- CLI：`orchestrate --keep-workspaces <n>`（默认 10，0 全保留）。
- 测试：保留 2 个、keep=0 不清理、CLI keep=1 只留一个。

## T-018 审批可发现性

- 新增 `scheduler.ListApprovals(planPath)`，无审批时返回 `[]`。
- CLI：`approve --plan plan.json --list`，输出 JSON 数组；既有 `--task` 路径不变。
- 测试：阻塞后列出 `pending`，批准后列出 `approved`。

## T-019 崩溃安全

- scheduler 的 `writeJSON`（tasks/approvals/report）改为同目录 temp + rename 原子写。
- runtime 的 `status.json` 同样改为原子写。
- 新增真实 SIGKILL 集成测试：
  - 子进程执行 `orchestrate`，任务写入 marker 后 SIGKILL 编排进程；
  - 断言无终态任务文件、审计存在；
  - 改写 plan 后 `--resume` 成功，被中断任务重跑。
- 测试用轮询 marker（最长 5s），清理任务进程组，避免固定 sleep 的 flaky。

## 验证

见 `docs/artifacts/implementation/B13-selfcheck.txt`：gofmt 干净、`go vet`、`go test`、`go test -race ./...` 全绿。

## 已知限制

- 原子写未调用 fsync，掉电场景仍可能丢最后一次写入（rename 保证不出现半写文件）。
- SIGKILL 测试依赖 Linux 进程组信号；其他平台需跳过。
- 保留策略按 project/task 计数，不按磁盘容量或时间。
