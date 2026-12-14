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
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

interface HeroProps {
  isAuthenticated: boolean
}

/**
 * 首页首屏：单列文案 + 流线背景。
 *
 * 视觉遵循 DSH：墨色主按钮、0.5px 发丝线、11px 等宽代码、
 * 半透明高层表面靠 elevation 而非重投影。
 * 线条背景是挂在 .ynl 根上的全局装饰层（见 ./threads.tsx），不随首屏裁切。
 */
export function Hero(props: HeroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'

  return (
    <section className='ynl-hero'>
      <div className='ynl__shell'>
        <div className='ynl-hero__grid'>
          <div className='ynl-hero__copy'>
            <span className='ynl-eyebrow'>
              {t('AI Application Infrastructure Foundation')}
            </span>

            <h1 className='ynl-hero__title'>
              {t('Unified API Gateway for')}
              <span className='ynl-hero__title-sub'>
                {t('Vast Range of AI Models')}
              </span>
            </h1>

            <p className='ynl-hero__desc'>
              {t(
                'Access a vast selection of models via a standard, unified API protocol. Power AI applications, manage digital assets, and connect the Future.'
              )}
            </p>

            <div className='ynl-hero__actions'>
              {props.isAuthenticated ? (
                <Link to='/dashboard' className='ynl-btn ynl-btn--ink'>
                  {t('Go to Dashboard')}
                  <ArrowRight className='size-4' strokeWidth={1.8} />
                </Link>
              ) : (
                <>
                  <Link to='/sign-up' className='ynl-btn ynl-btn--ink'>
                    {t('Get Started')}
                    <ArrowRight className='size-4' strokeWidth={1.8} />
                  </Link>
                  <Link to='/sign-in' className='ynl-btn ynl-btn--hairline'>
                    {t('Sign In')}
                  </Link>
                </>
              )}
              <a
                href={docsUrl}
                target='_blank'
                rel='noopener noreferrer'
                className='ynl-btn ynl-btn--quiet'
              >
                {t('Docs')}
              </a>
            </div>

            <div className='ynl-hero__meta'>
              <span className='ynl-hero__meta-item'>
                OpenAI · Claude · Gemini
              </span>
              <span className='ynl-hero__meta-dot' />
              <span className='ynl-hero__meta-item'>SSE 流式</span>
              <span className='ynl-hero__meta-dot' />
              <span className='ynl-hero__meta-item'>同渠道重试 + 会话亲和</span>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
