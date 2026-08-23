# 复现说明

## Bug 是什么

远程仓库没有返回默认分支时，README 相对图片封面解析会对空分支值执行切片，导致同步流程崩溃。

## 如何触发

模拟托管平台返回空的默认分支，并让仓库 README 包含相对路径图片，再执行封面地址解析。

## 根因

`pkg/github/client.go` 和 `pkg/gitee/client.go` 负责读取并清理远程仓库的 `DefaultBranch`，`internal/service/sync_cover.go` 的 `SyncService.resolveImageURL` 在该字段为空时仍执行 `remote.DefaultBranch[:1]`。空字符串没有可切片内容，异常沿着同步服务的 README 封面生成链路传播并触发 panic。

涉及符号：GithubClient.GetRepository、GiteeClient.GetRepository、SyncService.resolveImageURL、remoteRepo.DefaultBranch。

## 运行指令

```bash
go test ./internal/service -v -run '^TestMissingDefaultBranchDoesNotCrashCoverResolution$' -count=1
```

## 错误信息

测试在缺少默认分支的仓库上解析相对图片封面时触发切片越界。

## 错误堆栈

```text
=== RUN   TestMissingDefaultBranchDoesNotCrashCoverResolution
--- FAIL: TestMissingDefaultBranchDoesNotCrashCoverResolution (0.00s)
panic: runtime error: slice bounds out of range [:1] with length 0 [recovered, repanicked]

goroutine 35 [running]:
opensource-hub/internal/service.(*SyncService).resolveImageURL(...)
opensource-hub/internal/service.TestMissingDefaultBranchDoesNotCrashCoverResolution(...)
--- FAIL: TestMissingDefaultBranchDoesNotCrashCoverResolution (0.00s)
FAIL
FAIL	opensource-hub/internal/service	1.832s
FAIL
```
