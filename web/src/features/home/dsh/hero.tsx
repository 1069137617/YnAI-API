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
 * 首页首屏：左文案 + 右请求演示。
 *
 * 视觉遵循 DSH：墨色主按钮、0.5px 发丝线、11px 等宽代码、
 * 半透明高层表面靠 elevation 而非重投影。
 */
export function Hero(props: HeroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'

  const metrics = [
    { label: t('First token'), value: '1.62s' },
    { label: '', value: '187 t/s' },
    { label: '', value: '31 tokens' },
    { label: '', value: '¥0.00087' },
  ]

  return (
    <section className='ynl-hero'>
      <div className='ynl__shell'>
        <div className='ynl-hero__grid'>
          <div>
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

          <div className='ynl-demo'>
            <div className='ynl-demo__head'>
              <span className='ynl-demo__title'>{t('Simulated request')}</span>
              <span className='ynl-demo__status'>
                <span className='ynl-demo__status-dot' />
                {t('Live routing')}
              </span>
            </div>

            <div className='ynl-demo__block'>
              <div className='ynl-demo__row'>
                <span className='ynl-demo__verb'>POST</span>
                <span>/v1/chat/completions</span>
              </div>
              <pre className='ynl-demo__code'>
                {`{
  `}
                <span className='ynl-demo__key'>"model"</span>
                {`: "deepseek-v4.1-flash",
  `}
                <span className='ynl-demo__key'>"stream"</span>
                {`: true,
  `}
                <span className='ynl-demo__key'>"messages"</span>
                {`: [
    { "role": "user", "content": "`}
                {t('Introduce this gateway')}
                {`" }
  ]
}`}
              </pre>
            </div>

            <div className='ynl-demo__block'>
              <div className='ynl-demo__row'>
                <span className='ynl-demo__verb'>200</span>
                <span>{t('Response')}</span>
              </div>
              <p className='ynl-demo__answer'>
                你好！这次请求经由 YnAI 网关路由到 DeepSeek V4.1 Flash， 首字
                1.62 秒，生成速度 187 t/s。
              </p>
              <div className='ynl-demo__metrics'>
                {metrics.map((item) => (
                  <span key={item.value}>
                    {item.label ? `${item.label} ` : ''}
                    {item.value}
                  </span>
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
