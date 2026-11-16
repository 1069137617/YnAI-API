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
import type { SystemLogLine } from './types'

// 终端里最多渲染的行数。缓存可以到 2000 行，但一次只画最近 600 行，
// 高并发时也不会因为 DOM 太多而掉帧。
export const MAX_RENDERED_LINES = 600
// 裁剪缓冲：跟随状态下允许先涨到 600 + 60 行，攒够一批才从顶部裁回去。
// 如果每来一条日志就删掉最旧一行，画面会跟着顶部的内容一起往上跳一行。
export const RENDERED_LINES_SLACK = 60

/**
 * 决定这一帧要画哪些行。
 *
 * 跟随状态下攒够一批再裁剪，让"删除最旧行"这件事批量发生；用户往上翻看
 * 历史时一行都不裁，此时顶部被删掉会让正在读的内容整体上移，视线会丢。
 */
export function visibleLogWindow(
  lines: SystemLogLine[],
  autoFollow: boolean
): SystemLogLine[] {
  if (!autoFollow || lines.length <= MAX_RENDERED_LINES + RENDERED_LINES_SLACK) {
    return lines
  }
  return lines.slice(lines.length - MAX_RENDERED_LINES)
}
