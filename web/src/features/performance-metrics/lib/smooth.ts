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
/**
 * 居中滑动平均，用于把逐小时指标连成趋势线。
 *
 * - 返回长度与输入一致，索引对齐，调用方不必重新匹配时间轴。
 * - 首尾按实际可用的邻居数取平均，而不是补零或复制端点，避免曲线端点被拉平。
 * - 非有限值（缺失小时）不参与平均；整窗都缺失时沿用原值，保持断档可见。
 */
export function movingAverage(values: number[], window = 3): number[] {
  if (window <= 1 || values.length === 0) {
    return [...values]
  }
  const radius = Math.floor(window / 2)
  return values.map((value, index) => {
    let total = 0
    let count = 0
    for (
      let cursor = Math.max(0, index - radius);
      cursor <= Math.min(values.length - 1, index + radius);
      cursor += 1
    ) {
      const neighbour = values[cursor]
      if (!Number.isFinite(neighbour)) continue
      total += neighbour
      count += 1
    }
    return count === 0 ? value : total / count
  })
}
