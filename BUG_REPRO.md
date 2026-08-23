# 复现说明

## Bug 是什么

公开页和个人徽标使用了过长的公开缓存时间，项目或个人展示内容更新后，客户端和缓存节点仍可能继续返回旧数据。

## 如何触发

先访问公开页和徽标，再更新项目或个人展示内容并重新请求这两个公开入口，观察响应的缓存策略。

## 根因

`api/router.go`、`internal/handler/handler_public.go` 和 `internal/service/page_service.go` 分别为公开入口、服务端渲染结果和徽标响应设置缓存策略。公开页仍使用 `max-age=600`，徽标仍使用 `max-age=86400`，更新后的内容因此会在较长时间内继续被缓存。失效机制属于跨入口缓存策略不一致，影响公开页和徽标的完整展示链路。

涉及符号：Handler.publicPage、Handler.BadgeSVG、PageService.RenderHTML、PageService.Badge。

## 运行指令

```bash
go test ./protected_tests -v -run '^TestPublicPageAndBadgeUseShortCacheWindow$' -count=1
```

## 错误信息

测试发现公开页和徽标的缓存窗口都超过了更新场景允许的时长。

## 错误堆栈

```text
=== RUN   TestPublicPageAndBadgeUseShortCacheWindow
    public_cache_policy_test.go:45: public page cache too long: "public, max-age=600"
    public_cache_policy_test.go:51: badge cache too long: "public, max-age=86400"
--- FAIL: TestPublicPageAndBadgeUseShortCacheWindow (0.00s)
FAIL
FAIL	opensource-hub/protected_tests	0.567s
FAIL
```
