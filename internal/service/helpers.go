package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"opensource-hub/internal/domain"
)

// idRandomBytes 决定随机部分的熵。8 字节 = 64 bit，全空间碰撞概率忽略不计，
// 远高于纳秒时间戳在并发下的分辨率上限。
const idRandomBytes = 8

// fallbackCounter 仅在 crypto/rand 读取失败时使用，原子自增保证退化路径下也不重复。
var fallbackCounter atomic.Uint64

// newID 生成带前缀的全局唯一标识。
//
// 线程安全：用 crypto/rand 读取随机字节，每个调用独立分配，不存在共享可变状态，
// 可被多个并发 goroutine（注册、建项目、导入、同步日志、截图/版本归一化）安全调用。
//
// 旧实现使用包级 `sequence uint64` 自增计数器配合 `time.Now().UnixNano()`，
// `sequence++` 非原子（read-modify-write 三步无锁），并发下会丢更新产生相同序号；
// 且纳秒时间戳在高并发下会落在同一纳秒，导致 `prefix_nano_seq` 三段完全相同、
// 返回对象标识重复，后续按 ID 的查询/更新/删除会指向错误对象。
func newID(prefix string) string {
	var buf [idRandomBytes]byte
	_, err := rand.Read(buf[:])
	if err != nil {
		// crypto/rand 失败极罕见（系统熵池枯竭）。退化为纳秒+进程内原子计数，
		// 保证即便退化路径下也不会产生重复 ID。
		return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), fallbackCounter.Add(1))
	}
	return fmt.Sprintf("%s_%s_%s", prefix, time.Now().Format("20060102"), hex.EncodeToString(buf[:]))
}

// defaultTheme 返回新用户注册时的默认主题配置，调用方可在登录后通过展示设置修改。
func defaultTheme(username string) domain.Theme {
	return domain.Theme{
		Template:    "cards",
		Primary:     "#ff6b4a",
		Mode:        "light",
		Radius:      "medium",
		FontScale:   "normal",
		Layout:      "grid",
		PageTitle:   strings.TrimSpace(username) + " / Open Source",
		PageSummary: "我的开源项目与技术探索",
	}
}

// radiusPx 将主题中的圆角档位映射为像素值，供前端内联样式使用。
func radiusPx(radius string) string {
	switch radius {
	case "sharp":
		return "6px"
	case "soft":
		return "26px"
	default:
		return "18px"
	}
}

// fontScale 将字号档位映射为缩放系数。
func fontScale(scale string) string {
	switch scale {
	case "large":
		return "1.12"
	case "small":
		return "0.9"
	default:
		return "1"
	}
}
