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
import { CheckCheck, RotateCcw, TerminalSquare } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

const TYPE_INTERVAL_MS = 42

interface RequestResponseDemoProps {
  className?: string
}

/**
 * Hero 演示：一条请求经网关路由后以流式返回。
 * 文案与用量都是示意值，真实的接入方式见下方请求体。
 */
export function RequestResponseDemo(props: RequestResponseDemoProps) {
  const { t } = useTranslation()
  const responseText = t(
    'This request was routed through the YnAI gateway to DeepSeek V4.1 Flash. First token in 0.62s at 187 t/s.'
  )
  const [visibleText, setVisibleText] = useState('')
  const [finished, setFinished] = useState(false)
  const timerRef = useRef<number | null>(null)

  const stopTyping = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current)
      timerRef.current = null
    }
  }, [])

  const play = useCallback(() => {
    stopTyping()
    if (
      typeof window !== 'undefined' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    ) {
      setVisibleText(responseText)
      setFinished(true)
      return
    }
    let index = 0
    setVisibleText('')
    setFinished(false)
    timerRef.current = window.setInterval(() => {
      index += 1
      setVisibleText(responseText.slice(0, index))
      if (index >= responseText.length) {
        stopTyping()
        setFinished(true)
      }
    }, TYPE_INTERVAL_MS)
  }, [responseText, stopTyping])

  useEffect(() => {
    play()
    return stopTyping
  }, [play, stopTyping])

  return (
    <div
      className={cn(
        'w-full max-w-[560px] overflow-hidden rounded-2xl border border-white/10',
        'bg-[linear-gradient(180deg,#12151d,#0c0e14)]',
        'shadow-[0_30px_80px_-40px_rgba(0,0,0,0.65),inset_0_1px_0_rgba(255,255,255,0.04)]',
        props.className
      )}
    >
      <div className='flex items-center justify-between gap-3 border-b border-white/8 px-4 py-3.5'>
        <span className='flex items-center gap-2 text-[13px] font-medium text-slate-100'>
          <TerminalSquare className='size-4 text-indigo-300' aria-hidden />
          {t('Simulated request')}
        </span>
        <span className='inline-flex items-center gap-1.5 rounded-full border border-white/10 px-2.5 py-0.5 text-[11px] text-slate-400'>
          <span className='size-1.5 rounded-full bg-emerald-400' />
          {t('Live routing')}
        </span>
      </div>

      <div className='px-4 py-3'>
        <div className='mb-1.5 flex items-center justify-between text-[10px] tracking-widest text-slate-500 uppercase'>
          <span>{t('Request')}</span>
          <span>stream</span>
        </div>
        <div className='rounded-xl border border-white/8 bg-black/20 px-3 py-2.5'>
          <div className='mb-1.5 flex items-center gap-2 font-mono text-[11px] text-slate-400'>
            <span className='rounded bg-indigo-400/15 px-1.5 py-px text-[10px] font-semibold text-indigo-200'>
              POST
            </span>
            /v1/chat/completions
          </div>
          <pre className='overflow-x-auto font-mono text-[11.5px] leading-[1.7] text-slate-300'>
            <code>
              {'{\n'}
              {'  '}
              <span className='text-violet-300'>&quot;model&quot;</span>
              {': '}
              <span className='text-teal-300'>
                &quot;deepseek-v4.1-flash&quot;
              </span>
              {',\n  '}
              <span className='text-violet-300'>&quot;stream&quot;</span>
              {': '}
              <span className='text-amber-200'>true</span>
              {',\n  '}
              <span className='text-violet-300'>&quot;messages&quot;</span>
              {': [{ '}
              <span className='text-violet-300'>&quot;role&quot;</span>
              {': '}
              <span className='text-teal-300'>&quot;user&quot;</span>
              {', '}
              <span className='text-violet-300'>&quot;content&quot;</span>
              {': '}
              <span className='text-teal-300'>
                &quot;{t('Introduce this gateway')}&quot;
              </span>
              {' }]\n'}
              {'}'}
            </code>
          </pre>
        </div>

        <div className='my-2.5 flex items-center gap-2 text-[10.5px] text-slate-500'>
          <span className='h-px flex-1 bg-white/10' />
          <span>{t('Auto routing')}</span>
          <span className='h-px flex-1 bg-white/10' />
        </div>

        <div className='rounded-xl border border-indigo-400/25 bg-indigo-400/[0.07] px-3 py-2.5'>
          <div className='mb-1.5 flex items-center gap-1.5 text-[10px] tracking-widest text-slate-500 uppercase'>
            <CheckCheck className='size-3 text-emerald-400' aria-hidden />
            {t('Response')}
          </div>
          <p
            aria-hidden
            className='min-h-[66px] text-[12.5px] leading-[1.72] text-slate-100'
          >
            {visibleText}
            {!finished && (
              <span className='ml-0.5 inline-block h-[13px] w-1.5 translate-y-0.5 animate-pulse rounded-sm bg-indigo-300' />
            )}
          </p>
          <p className='sr-only'>{responseText}</p>
          <div className='mt-2.5 flex flex-wrap gap-x-3.5 gap-y-1 text-[10.5px] text-slate-500 tabular-nums'>
            <span>
              {t('First token')}{' '}
              <b className='font-medium text-slate-200'>0.62s</b>
            </span>
            <span>
              <b className='font-medium text-slate-200'>187</b> t/s
            </span>
            <span>
              <b className='font-medium text-slate-200'>31</b> tokens
            </span>
            <span>
              <b className='font-medium text-slate-200'>¥0.00087</b>
            </span>
          </div>
        </div>
      </div>

      <div className='flex items-center justify-between gap-3 border-t border-white/8 bg-white/[0.02] px-4 py-2.5 text-[11px] text-slate-500'>
        <span>OpenAI · SSE</span>
        <button
          type='button'
          onClick={play}
          className='inline-flex items-center gap-1.5 rounded-md border border-white/12 px-2.5 py-1 text-[11px] text-slate-400 transition-colors hover:border-white/25 hover:text-slate-100 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-indigo-400'
        >
          <RotateCcw className='size-3' aria-hidden />
          {t('Replay')}
        </button>
      </div>
    </div>
  )
}
