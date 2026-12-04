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
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
)

func activeTimeSetting(startMinute, endMinute int) string {
	return fmt.Sprintf(
		`{"active_time_enabled":true,"active_time_start":"%02d:%02d","active_time_end":"%02d:%02d"}`,
		startMinute/60, startMinute%60, endMinute/60, endMinute%60,
	)
}

// excludingNowWindow 构造一个不含“当前分钟”的合法时间窗（不跨零点），
// 让测试不依赖运行时刻。
func excludingNowWindow() (start, end int) {
	now := time.Now()
	minute := now.Hour()*60 + now.Minute()
	start, end = minute-2, minute-1
	if start < 0 {
		start, end = minute+1, minute+2
	}
	return start, end
}

func TestChannelIsActiveAtParsesSettingsJSON(t *testing.T) {
	windowed := `{"active_time_enabled":true,"active_time_start":"09:00","active_time_end":"12:00"}`
	channel := &Channel{Id: 1, Status: 1, Setting: &windowed}

	if !channel.IsActiveAt(time.Date(2026, 11, 5, 10, 0, 0, 0, time.Local)) {
		t.Fatal("10:00 should be inside 09:00-12:00")
	}
	if channel.IsActiveAt(time.Date(2026, 11, 5, 13, 0, 0, 0, time.Local)) {
		t.Fatal("13:00 should be outside 09:00-12:00")
	}
	if channel.ActiveWindow == nil || channel.ActiveWindow[0] != 9*60 || channel.ActiveWindow[1] != 12*60 {
		t.Fatalf("window should be parsed once and cached: %+v", channel.ActiveWindow)
	}
}

func TestChannelWithoutSettingIsAlwaysActive(t *testing.T) {
	channel := &Channel{Id: 2, Status: 1}
	if !channel.IsActiveAt(time.Date(2026, 11, 5, 3, 0, 0, 0, time.Local)) {
		t.Fatal("channel without settings should be active all day")
	}
	if channel.ActiveWindow != nil {
		t.Fatalf("no window expected, got %+v", channel.ActiveWindow)
	}
}

func TestFillActiveTimeViewMarksInactiveWindow(t *testing.T) {
	start, end := excludingNowWindow()
	windowed := activeTimeSetting(start, end)
	channel := &Channel{Id: 3, Status: common.ChannelStatusEnabled, Setting: &windowed}
	FillActiveTimeView([]*Channel{channel})

	expected := fmt.Sprintf("%02d:%02d-%02d:%02d", start/60, start%60, end/60, end%60)
	if channel.ActiveTimeWindowText != expected {
		t.Fatalf("unexpected window text: %q", channel.ActiveTimeWindowText)
	}
	if !channel.ActiveTimeInactive {
		t.Fatal("channel should be reported inactive outside its window")
	}

	disabled := `{}`
	off := &Channel{Id: 4, Status: common.ChannelStatusEnabled, Setting: &disabled}
	FillActiveTimeView([]*Channel{off})
	if off.ActiveTimeInactive || off.ActiveTimeWindowText != "" {
		t.Fatalf("channel without window should stay active: %+v", off)
	}
}

func TestFilterCandidateIDsDropsChannelsOutsideActiveWindow(t *testing.T) {
	start, end := excludingNowWindow()
	windowedSetting := activeTimeSetting(start, end)
	windowed := &Channel{Id: 910001, Status: common.ChannelStatusEnabled, Setting: &windowedSetting}
	ordinary := &Channel{Id: 910002, Status: common.ChannelStatusEnabled}

	channelSyncLock.Lock()
	previous := channelsIDM
	channelsIDM = map[int]*Channel{windowed.Id: windowed, ordinary.Id: ordinary}
	t.Cleanup(func() {
		channelsIDM = previous
		channelSyncLock.Unlock()
	})

	kept, emptiedBy := filterCandidateIDs([]int{windowed.Id, ordinary.Id}, "gpt-4", nil, 0)
	if len(kept) != 1 || kept[0] != ordinary.Id {
		t.Fatalf("channel outside its active window should be dropped, kept=%v", kept)
	}
	if emptiedBy != "" {
		t.Fatalf("window filtering must not be attributed to a request filter, got %q", emptiedBy)
	}

	// 全部落在时间段外时，候选为空，调用方按“没有可用渠道”处理。
	kept, _ = filterCandidateIDs([]int{windowed.Id}, "gpt-4", nil, 0)
	if len(kept) != 0 {
		t.Fatalf("expected no candidate, got %v", kept)
	}
}

func TestFilterCandidateIDsAllowsRetryFallbackOnlyOnRetry(t *testing.T) {
	start, end := excludingNowWindow()
	fallbackSetting := fmt.Sprintf(
		`{"active_time_enabled":true,"active_time_start":"%02d:%02d","active_time_end":"%02d:%02d","active_time_retry_fallback":true}`,
		start/60, start%60, end/60, end%60,
	)
	fallback := &Channel{Id: 920001, Status: common.ChannelStatusEnabled, Setting: &fallbackSetting}

	channelSyncLock.Lock()
	previous := channelsIDM
	channelsIDM = map[int]*Channel{fallback.Id: fallback}
	t.Cleanup(func() {
		channelsIDM = previous
		channelSyncLock.Unlock()
	})

	if kept, _ := filterCandidateIDs([]int{fallback.Id}, "gpt-4", nil, 0); len(kept) != 0 {
		t.Fatalf("first attempt must not use a channel outside its window, got %v", kept)
	}
	if kept, _ := filterCandidateIDs([]int{fallback.Id}, "gpt-4", nil, 1); len(kept) != 1 {
		t.Fatalf("retry should be able to fall back to the channel, got %v", kept)
	}
}
