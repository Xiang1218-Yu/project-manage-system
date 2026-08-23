package service

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"opensource-hub/internal/domain"
)

var sequence uint64

func newID(prefix string) string {
	n := atomic.AddUint64(&sequence, 1)
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), n)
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
