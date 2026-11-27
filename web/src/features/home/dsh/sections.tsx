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
import {
  Code2,
  DollarSign,
  Gauge,
  Globe2,
  ShieldCheck,
  Zap,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

interface SectionProps {
  isAuthenticated?: boolean
}

/** 能力条：四列数字，发丝线分隔，无图标装饰 */
export function CapabilityStrip() {
  const { t } = useTranslation()
  const items = [
    { value: '40+', label: t('upstream services integrated') },
    { value: '100+', label: t('model billing support') },
    { value: '5', label: t('compatible API routes') },
    { value: '10', label: t('scheduling controls') },
  ]

  return (
    <section>
      <div className='ynl__shell'>
        <div className='ynl-strip'>
          {items.map((item) => (
            <div key={item.label} className='ynl-strip__item'>
              <div className='ynl-strip__value'>{item.value}</div>
              <div className='ynl-strip__label'>{item.label}</div>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

/** 特性网格：三列发丝卡片，图标退到中性色，不做彩虹强调 */
export function FeatureGrid() {
  const { t } = useTranslation()

  const features = [
    {
      icon: <Zap className='size-4' strokeWidth={1.6} />,
      title: t('Lightning Fast'),
      desc: t(
        'Optimized network architecture ensures millisecond response times'
      ),
      tags: ['OpenAI', 'Claude', 'Gemini', 'DeepSeek'],
    },
    {
      icon: <ShieldCheck className='size-4' strokeWidth={1.6} />,
      title: t('Secure & Reliable'),
      desc: t(
        'Enterprise-grade security with comprehensive permission management'
      ),
      tags: ['RBAC', 'TOTP', 'Passkey'],
    },
    {
      icon: <Globe2 className='size-4' strokeWidth={1.6} />,
      title: t('Global Coverage'),
      desc: t('Multi-region deployment for stable global access'),
      tags: [t('Load Balancing'), t('Rate Limiting'), t('Cost Tracking')],
    },
    {
      icon: <Code2 className='size-4' strokeWidth={1.6} />,
      title: t('Developer Friendly'),
      desc: t('Compatible API routes for common AI application workflows'),
      tags: ['API', 'SDK', 'CLI', 'Docs'],
    },
    {
      icon: <Gauge className='size-4' strokeWidth={1.6} />,
      title: t('High Performance'),
      desc: t('Support for high concurrency with automatic load balancing'),
      tags: ['Channel Affinity', 'Same-Channel Retry'],
    },
    {
      icon: <DollarSign className='size-4' strokeWidth={1.6} />,
      title: t('Transparent Billing'),
      desc: t('Pay-as-you-go with real-time usage monitoring'),
      tags: ['Quota', 'Ratio', 'Usage Logs'],
    },
  ]

  return (
    <section className='ynl-section'>
      <div className='ynl__shell'>
        <div className='ynl-section__head'>
          <p className='ynl-section__eyebrow'>{t('Core Features')}</p>
          <h2 className='ynl-section__title'>
            {t('Built for developers,')} {t('designed for scale')}
          </h2>
        </div>

        <div className='ynl-cards'>
          {features.map((feature) => (
            <article key={feature.title} className='ynl-card'>
              <div className='ynl-card__icon'>{feature.icon}</div>
              <h3 className='ynl-card__title'>{feature.title}</h3>
              <p className='ynl-card__desc'>{feature.desc}</p>
              <div className='ynl-card__tags'>
                {feature.tags.map((tag) => (
                  <span key={tag} className='ynl-tag'>
                    {tag}
                  </span>
                ))}
              </div>
            </article>
          ))}
        </div>
      </div>
    </section>
  )
}

/** 三步上手：编号 + 发丝竖线，不用胶囊步骤条 */
export function Workflow() {
  const { t } = useTranslation()

  const steps = [
    {
      index: '01',
      title: t('Configure'),
      desc: t(
        'Add your API keys, set up channels and configure access permissions'
      ),
    },
    {
      index: '02',
      title: t('Connect'),
      desc: t(
        'Connect through OpenAI, Claude, Gemini, and other compatible API routes'
      ),
    },
    {
      index: '03',
      title: t('Monitor'),
      desc: t('Track usage, costs and performance with real-time analytics'),
    },
  ]

  return (
    <section className='ynl-section'>
      <div className='ynl__shell'>
        <div className='ynl-section__head'>
          <p className='ynl-section__eyebrow'>{t('How It Works')}</p>
          <h2 className='ynl-section__title'>
            {t('Three steps to get started')}
          </h2>
        </div>

        <div className='ynl-steps'>
          {steps.map((step) => (
            <div key={step.index} className='ynl-step'>
              <span className='ynl-step__index'>{step.index}</span>
              <h3 className='ynl-step__title'>{step.title}</h3>
              <p className='ynl-step__desc'>{step.desc}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

/** 收尾面板：整块墨色，反转按钮，不再叠渐变光斑 */
export function CtaBand(props: SectionProps) {
  const { t } = useTranslation()

  return (
    <div className='ynl__shell'>
      <section className='ynl-cta'>
        <div>
          <h2 className='ynl-cta__title'>
            {t('Ready to simplify')} {t('your AI integration?')}
          </h2>
          <p className='ynl-cta__desc'>
            {t(
              'Deploy your own gateway and start routing requests through your configured upstream services.'
            )}
          </p>
        </div>

        <div className='ynl-cta__actions'>
          {props.isAuthenticated ? (
            <Link to='/dashboard' className='ynl-btn ynl-btn--ink'>
              {t('Go to Dashboard')}
            </Link>
          ) : (
            <Link to='/sign-up' className='ynl-btn ynl-btn--ink'>
              {t('Get Started')}
            </Link>
          )}
          <Link to='/pricing' className='ynl-btn ynl-btn--hairline'>
            {t('View Pricing')}
          </Link>
        </div>
      </section>
    </div>
  )
}
