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
import { describe, expect, test } from 'vitest'

import { humanCheckAction, meetsDifficultyPrefix } from '../human-check'

describe('humanCheckAction', () => {
  test('为登录、注册、发验证码、重置密码四类请求指定动作', () => {
    expect(humanCheckAction('post', '/api/user/login')).toBe('login')
    expect(humanCheckAction('post', '/api/user/register')).toBe('register')
    expect(humanCheckAction('get', '/api/verification')).toBe('send_email')
    expect(humanCheckAction('get', '/api/reset_password')).toBe(
      'reset_password'
    )
  })

  test('方法大小写不敏感，且忽略查询串', () => {
    expect(humanCheckAction('POST', '/api/user/login')).toBe('login')
    expect(humanCheckAction('get', '/api/verification?email=a%40b.c')).toBe(
      'send_email'
    )
  })

  test('其他请求不求解', () => {
    expect(humanCheckAction('post', '/api/user/login/2fa')).toBeNull()
    expect(humanCheckAction('get', '/api/user/self')).toBeNull()
    expect(humanCheckAction('post', '/api/verification')).toBeNull()
    expect(humanCheckAction(undefined, '/api/user/login')).toBeNull()
    expect(humanCheckAction('post', undefined)).toBeNull()
  })
})

describe('meetsDifficultyPrefix', () => {
  const digest = (...bytes: number[]): Uint8Array =>
    Uint8Array.from([
      ...bytes,
      ...Array.from({ length: 32 - bytes.length }, () => 0xff),
    ])

  test('难度为 0 时任何摘要都通过', () => {
    expect(meetsDifficultyPrefix(digest(0xff), 0)).toBe(true)
  })

  test('难度为 1 只看高半字节', () => {
    expect(meetsDifficultyPrefix(digest(0x0f), 1)).toBe(true)
    expect(meetsDifficultyPrefix(digest(0x10), 1)).toBe(false)
  })

  test('难度为 2 要求整个首字节为 0', () => {
    expect(meetsDifficultyPrefix(digest(0x00, 0x12), 2)).toBe(true)
    expect(meetsDifficultyPrefix(digest(0x01, 0x00), 2)).toBe(false)
  })

  test('奇数难度要求下一个字节的高半字节也是 0', () => {
    expect(meetsDifficultyPrefix(digest(0x00, 0x0f), 3)).toBe(true)
    expect(meetsDifficultyPrefix(digest(0x00, 0x10), 3)).toBe(false)
  })

  test('难度为 4 要求前两个字节全为 0', () => {
    expect(meetsDifficultyPrefix(digest(0x00, 0x00, 0xff), 4)).toBe(true)
    expect(meetsDifficultyPrefix(digest(0x00, 0x01), 4)).toBe(false)
  })

  test('难度超过摘要长度时不通过', () => {
    expect(meetsDifficultyPrefix(new Uint8Array([0, 0]), 5)).toBe(false)
  })
})
