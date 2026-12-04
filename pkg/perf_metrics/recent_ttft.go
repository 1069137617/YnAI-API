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
package perfmetrics

import "time"

// recentTtft 用已有的小时桶算“最近一小时该模型所有分组的平均首字延迟”，返回平均
// 值与参与平均的样本数。它只读已经聚合好的桶（库里 flush 过的 + 仍在热桶里的），
// 不额外记录样本；当前小时还没有人测到首字时，退回窗口内最近一个测到首字的桶，
// 这样刚过整点或模型短暂空闲时卡片仍然有意义。
func recentTtft(buckets map[int64]counters, now time.Time) (avgMs int64, count int64) {
	if value, ok := buckets[bucketStart(now.Unix())]; ok && value.ttftCount > 0 {
		return avg(value.ttftSumMs, value.ttftCount), value.ttftCount
	}
	latestTs := int64(0)
	for bucketTs, value := range buckets {
		if value.ttftCount > 0 && bucketTs > latestTs {
			latestTs = bucketTs
		}
	}
	if latestTs == 0 {
		return 0, 0
	}
	value := buckets[latestTs]
	return avg(value.ttftSumMs, value.ttftCount), value.ttftCount
}
