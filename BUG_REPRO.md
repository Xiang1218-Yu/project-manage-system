# 复现说明

## Bug 是什么

没有截图的项目访问公开详情页时，详情渲染链路会因空集合取首项而触发运行时崩溃。

## 如何触发

创建一个不包含截图的项目，再访问该项目的公开详情页。

## 根因

`internal/service/project_normalize.go` 的 `primaryScreenshot` 直接读取截图集合的第一个元素，没有处理空集合。`internal/service/page_service.go` 的 `PageService.ProjectDetail` 在渲染详情时调用该函数，`internal/handler/handler_public.go` 将请求转入该页面链路，因此空截图项目会沿着公开详情入口触发 panic。

涉及符号：primaryScreenshot、PageService.ProjectDetail、Handler.projectDetail。

## 运行指令

```bash
go test ./protected_tests -v -run '^TestProjectDetailWithoutScreenshotsDoesNotPanic$' -count=1
```

## 错误信息

测试访问无截图项目详情页时直接触发索引越界。

## 错误堆栈

```text
=== RUN   TestProjectDetailWithoutScreenshotsDoesNotPanic
--- FAIL: TestProjectDetailWithoutScreenshotsDoesNotPanic (0.00s)
panic: runtime error: index out of range [0] with length 0 [recovered, repanicked]

goroutine 35 [running]:
opensource-hub/internal/service.primaryScreenshot(...)
opensource-hub/internal/service.(*PageService).ProjectDetail(...)
opensource-hub/protected_tests.TestProjectDetailWithoutScreenshotsDoesNotPanic(...)
--- FAIL: TestProjectDetailWithoutScreenshotsDoesNotPanic (0.00s)
FAIL
FAIL	opensource-hub/protected_tests	2.374s
FAIL
```
