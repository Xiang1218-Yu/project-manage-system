# 复现说明

## Bug 是什么

并发注册账号和创建项目时，共享标识生成与持久化写入不同步，可能产生重复标识和错误对象关联。

## 如何触发

并发执行注册和项目创建请求，重复检查返回对象标识并读取持久化记录。

## 根因

`internal/service/helpers.go` 的 `newID` 使用非原子的共享序列；`internal/service/auth_service.go` 的注册流程和 `internal/service/project_service.go` 的创建流程都在各自写入前调用它。并发调用发生竞态后，序列更新可能丢失，重复标识会沿着 JSON 存储的更新链路进入记录，造成后续查询或更新无法可靠区分对象。

## 运行指令

```bash
go test ./protected_tests -race -v -run '^TestConcurrentRegisterAndProjectIDsRemainUnique$' -count=20
```

## 错误信息

并发测试同时报告共享标识生成的数据竞争和重复项目标识。

## 错误堆栈

```text
=== RUN   TestConcurrentRegisterAndProjectIDsRemainUnique
==================
WARNING: DATA RACE
Read at internal/service/helpers.go:14
  opensource-hub/internal/service.newID()
  opensource-hub/internal/service.(*AuthService).Register
Previous write at internal/service/helpers.go:14
  opensource-hub/internal/service.newID()
  opensource-hub/internal/service.(*ProjectService).Create
==================
    testing.go:1712: race detected during execution of test
--- FAIL: TestConcurrentRegisterAndProjectIDsRemainUnique (0.18s)
    concurrent_identity_test.go:84: duplicate project id: repo_1787399395553145000_255
FAIL
FAIL	opensource-hub/protected_tests	4.192s
FAIL
```
