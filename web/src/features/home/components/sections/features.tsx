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
import {
  Zap,
  Shield,
  Globe,
  Code,
  Gauge,
  DollarSign,
  Users,
  HeartHandshake,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

interface FeaturesProps {
  className?: string
}

export function Features(_props: FeaturesProps) {
  const { t } = useTranslation()

  const modelPills = [
    'OpenAI',
    'Claude',
    'Gemini',
    'DeepSeek',
    'Qwen',
    'GLM',
  ]

  const globalSteps = [
    t('Load Balancing'),
    t('Rate Limiting'),
    t('Cost Tracking'),
  ]

  const developerTags = ['API', 'SDK', 'CLI', 'Docs']

  const additionalFeatures = [
    {
      icon: <Gauge className='size-5' strokeWidth={1.5} />,
      title: t('High Performance'),
      desc: t('Support for high concurrency with automatic load balancing'),
    },
    {
      icon: <DollarSign className='size-5' strokeWidth={1.5} />,
      title: t('Transparent Billing'),
      desc: t('Pay-as-you-go with real-time usage monitoring'),
    },
    {
      icon: <Users className='size-5' strokeWidth={1.5} />,
      title: t('Team Collaboration'),
      desc: t('Multi-user management with flexible permission allocation'),
    },
    {
      icon: <HeartHandshake className='size-5' strokeWidth={1.5} />,
      title: t('Open Source'),
      desc: t('Community driven, self-hosted, and extensible'),
    },
  ]

  return (
    <section className='relative z-10 px-6 py-24 md:py-28'>
      <div className='mx-auto max-w-6xl'>
        <AnimateInView className='max-w-xl'>
          <p className='text-muted-foreground mb-3 text-xs font-medium tracking-widest uppercase'>
            {t('Core Features')}
          </p>
          <h2 className='text-2xl leading-tight font-bold tracking-tight md:text-3xl'>
            {t('Built for developers,')}
            <br />
            {t('designed for scale')}
          </h2>
        </AnimateInView>

        <div className='mt-9 grid grid-cols-1 gap-3.5 md:grid-cols-2'>
          <AnimateInView
            animation='fade-up'
            className='border-border/60 bg-card/60 hover:border-border rounded-2xl border p-6 transition-colors'
          >
            <div className='text-muted-foreground flex items-center gap-2 text-[11px] tabular-nums'>
              <Zap className='size-4 text-blue-400' />
              01
            </div>
            <h3 className='mt-2.5 text-base font-semibold'>
              {t('Lightning Fast')}
            </h3>
            <p className='text-muted-foreground mt-1.5 text-[13.5px] leading-relaxed'>
              {t(
                'Optimized network architecture ensures millisecond response times'
              )}
            </p>
            <div className='mt-4 flex flex-wrap gap-2'>
              {modelPills.map((name) => (
                <span
                  key={name}
                  className='border-border/50 bg-muted/20 text-muted-foreground rounded-md border px-2.5 py-1 text-[11px]'
                >
                  {name}
                </span>
              ))}
            </div>
          </AnimateInView>

          <AnimateInView
            animation='fade-up'
            delay={80}
            className='border-border/60 bg-card/60 hover:border-border relative overflow-hidden rounded-2xl border p-6 transition-colors'
          >
            <div className='text-muted-foreground flex items-center gap-2 text-[11px] tabular-nums'>
              <Shield className='size-4 text-emerald-400' />
              02
            </div>
            <h3 className='mt-2.5 text-base font-semibold'>
              {t('Secure & Reliable')}
            </h3>
            <p className='text-muted-foreground mt-1.5 max-w-[30em] text-[13.5px] leading-relaxed'>
              {t(
                'Enterprise-grade security with comprehensive permission management'
              )}
            </p>
            <div
              aria-hidden
              className='pointer-events-none absolute right-4 bottom-3 hidden size-24 sm:block'
            >
              <span className='absolute inset-0 rounded-full border border-emerald-500/20' />
              <span className='absolute inset-3 rounded-full border border-emerald-500/15' />
              <span className='absolute inset-6 rounded-full border border-emerald-500/10' />
              <span className='absolute inset-0 m-auto flex size-10 items-center justify-center rounded-xl bg-emerald-500/10 text-emerald-500'>
                <Shield className='size-5' strokeWidth={1.5} />
              </span>
            </div>
          </AnimateInView>

          <AnimateInView
            animation='fade-up'
            delay={40}
            className='border-border/60 bg-card/60 hover:border-border rounded-2xl border p-6 transition-colors'
          >
            <div className='text-muted-foreground flex items-center gap-2 text-[11px] tabular-nums'>
              <Globe className='size-4 text-violet-400' />
              03
            </div>
            <h3 className='mt-2.5 text-base font-semibold'>
              {t('Global Coverage')}
            </h3>
            <p className='text-muted-foreground mt-1.5 text-[13.5px] leading-relaxed'>
              {t('Multi-region deployment for stable global access')}
            </p>
            <div className='mt-4 space-y-2'>
              {globalSteps.map((step, index) => (
                <div
                  key={step}
                  className='text-muted-foreground flex items-center gap-2 text-xs'
                >
                  <span className='border-border/50 bg-muted/20 flex size-[18px] shrink-0 items-center justify-center rounded-[5px] border text-[10px]'>
                    {index + 1}
                  </span>
                  <span>{step}</span>
                </div>
              ))}
            </div>
          </AnimateInView>

          <AnimateInView
            animation='fade-up'
            delay={120}
            className='border-border/60 bg-card/60 hover:border-border rounded-2xl border p-6 transition-colors'
          >
            <div className='text-muted-foreground flex items-center gap-2 text-[11px] tabular-nums'>
              <Code className='size-4 text-amber-400' />
              04
            </div>
            <h3 className='mt-2.5 text-base font-semibold'>
              {t('Developer Friendly')}
            </h3>
            <p className='text-muted-foreground mt-1.5 text-[13.5px] leading-relaxed'>
              {t('Compatible API routes for common AI application workflows')}
            </p>
            <div className='mt-4 flex flex-wrap items-center gap-1.5'>
              {developerTags.map((tag) => (
                <span
                  key={tag}
                  className='border-border/50 text-muted-foreground rounded-md border px-2 py-0.5 text-[11px]'
                >
                  {tag}
                </span>
              ))}
              <span className='text-muted-foreground ml-1 flex items-center gap-1.5 text-xs'>
                <Code className='size-3.5 text-blue-500' />
                {t('Multi-protocol Compatible')}
              </span>
            </div>
          </AnimateInView>
        </div>

        <div className='mt-3.5 grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4'>
          {additionalFeatures.map((feature, index) => (
            <AnimateInView
              key={feature.title}
              delay={index * 80}
              animation='fade-up'
              className='border-border/60 bg-card/50 rounded-xl border p-5'
            >
              <span className='text-muted-foreground'>{feature.icon}</span>
              <h3 className='mt-2.5 text-[13.5px] font-semibold'>
                {feature.title}
              </h3>
              <p className='text-muted-foreground mt-1 text-xs leading-relaxed'>
                {feature.desc}
              </p>
            </AnimateInView>
          ))}
        </div>
      </div>
    </section>
  )
}
