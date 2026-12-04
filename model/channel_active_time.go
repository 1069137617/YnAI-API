/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package model

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// ResolveActiveWindow 从渠道的 settings JSON 里解析「每天生效时间段」，把分钟区间
// 缓存到渠道对象上，避免每次选路都重新解析 JSON。未配置时间窗时 ActiveWindow
// 保持 nil，表示一直生效。
func (channel *Channel) ResolveActiveWindow() {
	if channel == nil || channel.activeWindowResolved {
		return
	}
	setting := channel.GetSetting()
	start, end, ok := setting.ActiveTimeWindow()
	if ok {
		window := [2]int{start, end}
		channel.ActiveWindow = &window
	} else {
		channel.ActiveWindow = nil
	}
	channel.activeTimeRetryFallback = setting.ActiveTimeRetryFallback
	channel.activeWindowResolved = true
}

// IsActiveAt 报告渠道在 now 时刻是否处于生效时间段内（服务器本地时间）。
// 未配置时间段的渠道一直生效；配置写坏（格式非法、开始不早于结束）也按一直生效处理。
func (channel *Channel) IsActiveAt(now time.Time) bool {
	if channel == nil {
		return false
	}
	channel.ResolveActiveWindow()
	if channel.ActiveWindow == nil {
		return true
	}
	minute := now.Hour()*60 + now.Minute()
	return minute >= channel.ActiveWindow[0] && minute < channel.ActiveWindow[1]
}

// AllowRetryFallback 报告渠道是否允许在时间段外作为「重试兜底」被选中。
// 只对配置了生效时间段的渠道有意义；首次选路永远不读这个开关。
func (channel *Channel) AllowRetryFallback() bool {
	if channel == nil {
		return false
	}
	channel.ResolveActiveWindow()
	return channel.activeTimeRetryFallback
}

// FillActiveTimeView 填充后台展示用的派生字段：渠道当前是否因为不在生效时间段
// 而处于禁用状态（数据库里的 status 不变），以及生效时间段文本。
func FillActiveTimeView(channels []*Channel) {
	now := time.Now()
	for _, channel := range channels {
		if channel == nil {
			continue
		}
		channel.ResolveActiveWindow()
		if channel.ActiveWindow == nil {
			channel.ActiveTimeInactive = false
			channel.ActiveTimeWindowText = ""
			continue
		}
		channel.ActiveTimeWindowText = formatActiveWindow(channel.ActiveWindow)
		channel.ActiveTimeInactive = channel.Status == common.ChannelStatusEnabled && !channel.IsActiveAt(now)
	}
}

func formatActiveWindow(window *[2]int) string {
	if window == nil {
		return ""
	}
	return fmt.Sprintf("%02d:%02d-%02d:%02d", window[0]/60, window[0]%60, window[1]/60, window[1]%60)
}
