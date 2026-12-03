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
 * 人机校验的浏览器端求解器。
 *
 * 服务端签发一次挑战，浏览器必须找出满足「sha256(seed:nonce) 前 difficulty
 * 个十六进制字符为 0」的 nonce，再把 `id.nonce` 作为凭据带回。它挡不住算力
 * 充足的定向攻击，但把每次尝试的成本从「一个 HTTP 请求」抬到了「一次哈希
 * 穷举」，足以打掉脚本刷登录、批量注册和邮件轰炸。
 */

/** 受保护的匿名入口，与后端 human_check_setting 的动作名保持一致。 */
export type HumanCheckAction =
  | 'login'
  | 'register'
  | 'send_email'
  | 'reset_password'

/** 求解结果回传的头。 */
export const HUMAN_CHECK_HEADER = 'X-Human-Check'

type HumanChallenge = {
  id: string
  seed: string
  difficulty: number
  expires_in?: number
  algorithm?: string
}

/** 需要求值的请求：方法 + 路径 → 动作。路径不含查询串。 */
const HUMAN_CHECK_ROUTES: ReadonlyArray<{
  method: string
  path: string
  action: HumanCheckAction
}> = [
  { method: 'post', path: '/api/user/login', action: 'login' },
  { method: 'post', path: '/api/user/register', action: 'register' },
  { method: 'get', path: '/api/verification', action: 'send_email' },
  { method: 'get', path: '/api/reset_password', action: 'reset_password' },
]

const CHALLENGE_PATH = '/api/human/challenge'
/** 服务端关闭人机校验后，这段时间内不再重复请求挑战。 */
const DISABLED_CACHE_MS = 60_000
/** 单次求解的硬上限，超时就放弃，宁可让服务端按 monitor 放行也不卡住页面。 */
const SOLVE_TIMEOUT_MS = 10_000
/** 每算这么多轮让出一次事件循环，避免长时间占住主线程。 */
const YIELD_INTERVAL = 512

let disabledUntil = 0

/** 把请求映射到需要求值的动作；不需要求值时返回 null。 */
export function humanCheckAction(
  method?: string,
  url?: string
): HumanCheckAction | null {
  if (!method || !url) return null
  const normalizedMethod = method.toLowerCase()
  const path = url.split('?')[0]
  const matched = HUMAN_CHECK_ROUTES.find(
    (route) => route.method === normalizedMethod && route.path === path
  )
  return matched?.action ?? null
}

/**
 * 判断摘要是否满足前导零要求。difficulty 是十六进制位数，因此按整字节比较，
 * 奇数位时再检查高半字节——比转成十六进制字符串快得多。
 */
export function meetsDifficultyPrefix(
  digest: Uint8Array,
  difficulty: number
): boolean {
  const fullBytes = Math.floor(difficulty / 2)
  const requiredBytes = Math.ceil(difficulty / 2)
  if (requiredBytes > digest.length) return false
  for (let index = 0; index < fullBytes; index += 1) {
    if (digest[index] !== 0) return false
  }
  if (difficulty % 2 === 1) {
    return digest[fullBytes] >> 4 === 0
  }
  return true
}

/** 取一张挑战；服务端关闭或动作未启用时返回 null。 */
async function fetchChallenge(
  action: HumanCheckAction
): Promise<HumanChallenge | null> {
  if (Date.now() < disabledUntil) return null
  const response = await fetch(
    `${CHALLENGE_PATH}?action=${encodeURIComponent(action)}`,
    { credentials: 'same-origin', headers: { Accept: 'application/json' } }
  )
  if (!response.ok) return null
  const payload = (await response.json()) as {
    success?: boolean
    data?: HumanChallenge | null
  }
  if (payload.success !== true) return null
  const challenge = payload.data
  if (!challenge?.id || !challenge.seed) {
    disabledUntil = Date.now() + DISABLED_CACHE_MS
    return null
  }
  return challenge
}

/** 穷举 nonce 直到满足难度；超时或环境不支持时返回 null。 */
async function solveChallenge(
  challenge: HumanChallenge
): Promise<string | null> {
  const subtle = globalThis.crypto?.subtle
  if (!subtle) return null
  const encoder = new TextEncoder()
  const prefix = `${challenge.seed}:`
  const difficulty = Math.min(Math.max(challenge.difficulty, 1), 8)
  const startedAt = Date.now()
  for (let nonce = 0; nonce < Number.MAX_SAFE_INTEGER; nonce += 1) {
    if (nonce % YIELD_INTERVAL === YIELD_INTERVAL - 1) {
      if (Date.now() - startedAt > SOLVE_TIMEOUT_MS) return null
      await new Promise((resolve) => setTimeout(resolve, 0))
    }
    const digest = await subtle.digest(
      'SHA-256',
      encoder.encode(prefix + nonce)
    )
    if (meetsDifficultyPrefix(new Uint8Array(digest), difficulty)) {
      return `${challenge.id}.${nonce}`
    }
  }
  return null
}

/**
 * 求解一次人机校验，返回可直接放进请求头的凭据。
 * 任何失败都返回 null：客户端不替服务端做决定，是否拦截由服务端判断。
 */
export async function solveHumanCheck(
  action: HumanCheckAction
): Promise<string | null> {
  try {
    const challenge = await fetchChallenge(action)
    if (!challenge) return null
    return await solveChallenge(challenge)
  } catch {
    return null
  }
}
