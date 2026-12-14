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
import { Hero } from './hero'
import { CtaBand, CapabilityStrip, FeatureGrid, Workflow } from './sections'
import { ThreadsBackdrop } from './threads'

import './landing.css'

interface DshHomeProps {
  isAuthenticated: boolean
}

/**
 * 首页（DSH 设计语言版）。
 *
 * 与控制台共用 PublicLayout（导航与页脚不变），只替换首页正文：
 * 纸白/石墨蓝黑底色、墨色主按钮、0.5px 发丝线、等宽小字代码卡。
 */
export function DshHome(props: DshHomeProps) {
  return (
    <div className='ynl'>
      {/* 全局背景：固定铺满视口，各板块浮在它上面（卡片自身的表面色会遮住线条） */}
      <ThreadsBackdrop className='ynl-threads' />

      <Hero isAuthenticated={props.isAuthenticated} />
      <CapabilityStrip />
      <FeatureGrid />
      <Workflow />
      <CtaBand isAuthenticated={props.isAuthenticated} />
    </div>
  )
}
