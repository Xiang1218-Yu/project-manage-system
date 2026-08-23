# 复现说明

## Bug 是什么

个人资料局部更新只提交简介或头像时，账号用户名和邮箱会被空值覆盖，后续登录和密码找回因此无法正常使用。

## 如何触发

先注册账号，再只提交个人简介或头像更新资料，随后使用原用户名登录并按原邮箱发起密码找回。

## 根因

`internal/handler/handler.go` 将局部资料请求解码为用户对象，`internal/domain/models.go` 负责应用允许更新的资料字段，但 `internal/service/auth_service.go` 的 `AuthService.UpdateProfile` 随后又把输入对象中的空 `Username` 和 `Email` 写回持久化用户。局部请求未携带身份字段时，空值覆盖了原账号身份，影响资料更新、登录和密码找回的跨层数据流。

涉及符号：Handler.profile、User.ApplyProfilePatch、AuthService.UpdateProfile、User.Username、User.Email。

## 运行指令

```bash
go test ./protected_tests -v -run '^TestProfilePatchPreservesAccountIdentity$' -count=1
```

## 错误信息

测试完成资料局部更新后发现用户名和邮箱均已被清空。

## 错误堆栈

```text
=== RUN   TestProfilePatchPreservesAccountIdentity
    profile_patch_preserves_identity_test.go:52: account identity was cleared: username="" email=""
--- FAIL: TestProfilePatchPreservesAccountIdentity (0.01s)
FAIL
FAIL	opensource-hub/protected_tests	0.526s
FAIL
```
