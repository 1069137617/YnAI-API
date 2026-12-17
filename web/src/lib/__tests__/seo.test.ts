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
import { describe, expect, it } from 'vitest'

import {
  applyDocumentSeo,
  documentLangFor,
  documentTitleFor,
  modelNameFromPath,
  normalizeSeoPath,
} from '@/lib/seo'

const translate = (key: string) => {
  const dictionary: Record<string, string> = {
    'Model Square': '模型广场',
    Rankings: '排行榜',
    About: '关于',
    Docs: '文档',
    'User Agreement': '用户协议',
    'Privacy Policy': '隐私政策',
  }
  return dictionary[key] ?? key
}

describe('normalizeSeoPath', () => {
  it('去掉末尾斜杠并把空路径归一成根路径', () => {
    expect(normalizeSeoPath('/pricing/')).toBe('/pricing')
    expect(normalizeSeoPath('/pricing//')).toBe('/pricing')
    expect(normalizeSeoPath('')).toBe('/')
    expect(normalizeSeoPath('/')).toBe('/')
  })
})

describe('modelNameFromPath', () => {
  it('只在模型详情路径下返回模型名', () => {
    expect(modelNameFromPath('/pricing/deepseek-v4.1-flash')).toBe(
      'deepseek-v4.1-flash'
    )
    expect(modelNameFromPath('/pricing/')).toBeUndefined()
    expect(modelNameFromPath('/pricing')).toBeUndefined()
    expect(modelNameFromPath('/dashboard')).toBeUndefined()
  })

  it('解码转义过的模型名', () => {
    expect(modelNameFromPath('/pricing/gpt%205')).toBe('gpt 5')
  })
})

describe('documentTitleFor', () => {
  it('首页只用站点名', () => {
    expect(
      documentTitleFor({ pathname: '/', systemName: 'YnAI API', translate })
    ).toBe('YnAI API')
  })

  it('公开页拼上页面名', () => {
    expect(
      documentTitleFor({
        pathname: '/pricing',
        systemName: 'YnAI API',
        translate,
      })
    ).toBe('模型广场 · YnAI API')
  })

  it('模型详情页带上模型名', () => {
    expect(
      documentTitleFor({
        pathname: '/pricing/deepseek-v4.1-flash',
        systemName: 'YnAI API',
        translate,
      })
    ).toBe('deepseek-v4.1-flash · 模型广场 · YnAI API')
  })

  it('控制台页面不编造标题，只回落到站点名', () => {
    expect(
      documentTitleFor({
        pathname: '/dashboard',
        systemName: 'YnAI API',
        translate,
      })
    ).toBe('YnAI API')
  })

  it('文档首页与文档子页都带上“文档”前缀', () => {
    expect(
      documentTitleFor({ pathname: '/docs', systemName: 'YnAI API', translate })
    ).toBe('文档 · YnAI API')
    expect(
      documentTitleFor({
        pathname: '/docs/quickstart/',
        systemName: 'YnAI API',
        translate,
      })
    ).toBe('文档 · YnAI API')
  })

  it('站点名为空时不留下孤立分隔符', () => {
    expect(
      documentTitleFor({ pathname: '/pricing', systemName: '', translate })
    ).toBe('模型广场')
  })
})

describe('documentLangFor', () => {
  it('把界面语言码转成 BCP-47 标签', () => {
    expect(documentLangFor('zhCN')).toBe('zh-CN')
    expect(documentLangFor('zhTW')).toBe('zh-TW')
    expect(documentLangFor('en')).toBe('en')
  })

  it('未知或缺失语言回落成 en', () => {
    expect(documentLangFor(undefined)).toBe('en')
    expect(documentLangFor('')).toBe('en')
  })
})

describe('applyDocumentSeo', () => {
  it('同时更新标签页标题与 html lang', () => {
    document.documentElement.lang = 'zh-CN'
    applyDocumentSeo({
      pathname: '/rankings',
      systemName: 'YnAI API',
      translate,
      language: 'zhTW',
    })

    expect(document.title).toBe('排行榜 · YnAI API')
    expect(document.documentElement.lang).toBe('zh-TW')
  })
})
