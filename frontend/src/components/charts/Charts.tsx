// Wykresy w czystym SVG (bez bibliotek): słupkowy (miesiące) i pierścieniowy
// (kategorie). Każdy ma podpowiedź po najechaniu, legendę i opis dla
// czytników ekranu; kwoty mają klasę .amount (tryb prywatny je rozmywa).
import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useI18n } from '../../i18n/I18nProvider'

export interface BarDatum {
  key: string
  label: string
  value: number
  muted?: boolean // np. prognoza
  title?: string
}

function niceMax(v: number): number {
  if (v <= 0) return 1
  const pow = 10 ** Math.floor(Math.log10(v))
  const n = v / pow
  const step = n <= 1 ? 1 : n <= 2 ? 2 : n <= 2.5 ? 2.5 : n <= 5 ? 5 : 10
  return step * pow
}

export function BarChart(props: { data: BarDatum[]; currency: string; title: string; legend?: ReactNode; height?: number }) {
  const { money, number } = useI18n()
  const [hover, setHover] = useState<number | null>(null)
  // szerokość SVG = szerokość kontenera, żeby podpisy osi miały stały rozmiar
  const boxRef = useRef<HTMLDivElement>(null)
  const [W, setW] = useState(720)
  useEffect(() => {
    const el = boxRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(([entry]) => setW(Math.max(280, Math.round(entry.contentRect.width))))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  const H = props.height ?? 260
  const pad = { top: 16, right: 12, bottom: 34, left: 56 }
  const innerW = W - pad.left - pad.right
  const innerH = H - pad.top - pad.bottom
  const max = niceMax(Math.max(...props.data.map((d) => d.value), 0))
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => f * max)
  const slot = innerW / Math.max(props.data.length, 1)
  const barW = Math.min(36, slot * 0.62)
  const y = (v: number) => pad.top + innerH - (v / max) * innerH
  // podpis co n-ty słupek, żeby etykiety (ok. 64 px) nie nachodziły na siebie
  const every = Math.max(1, Math.ceil(64 / slot))

  return (
    <figure className="chart">
      <figcaption className="sr-only">{props.title}</figcaption>
      {props.legend && <div className="chart-legend">{props.legend}</div>}
      <div className="chart-box" ref={boxRef} onMouseLeave={() => setHover(null)}>
        <svg viewBox={`0 0 ${W} ${H}`} width={W} height={H} role="img" aria-label={props.title}>
          <defs>
            <pattern id="hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
              <rect width="6" height="6" fill="var(--bar-projected-bg)" />
              <line x1="0" y1="0" x2="0" y2="6" stroke="var(--bar-projected)" strokeWidth="3" />
            </pattern>
          </defs>
          {ticks.map((tv) => (
            <g key={tv}>
              <line x1={pad.left} x2={W - pad.right} y1={y(tv)} y2={y(tv)} className="grid-line" />
              <text x={pad.left - 8} y={y(tv) + 4} className="axis-label amount" textAnchor="end">
                {number(tv)}
              </text>
            </g>
          ))}
          {props.data.map((d, i) => {
            const x = pad.left + slot * i + (slot - barW) / 2
            const h = Math.max(((d.value / max) * innerH) | 0, d.value > 0 ? 2 : 0)
            const top = pad.top + innerH - h
            const r = Math.min(4, h / 2, barW / 2)
            const path = h > 0 ? `M${x},${pad.top + innerH} V${top + r} Q${x},${top} ${x + r},${top} H${x + barW - r} Q${x + barW},${top} ${x + barW},${top + r} V${pad.top + innerH} Z` : ''
            return (
              <g key={d.key}>
                {path && <path d={path} className={`bar${d.muted ? ' bar-muted' : ''}${hover === i ? ' bar-hover' : ''}`} fill={d.muted ? 'url(#hatch)' : undefined} />}
                {i % every === 0 && (
                  <text x={x + barW / 2} y={H - 12} className="axis-label" textAnchor="middle">
                    {d.label}
                  </text>
                )}
                {/* większy obszar najechania niż sam słupek */}
                <rect x={pad.left + slot * i} y={pad.top} width={slot} height={innerH} fill="transparent" onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)} tabIndex={0} aria-label={`${d.title ?? d.label}: ${money(d.value, props.currency)}`} />
              </g>
            )
          })}
        </svg>
        {hover !== null && props.data[hover] && (
          <div className="chart-tip" style={{ left: `${((pad.left + slot * hover + slot / 2) / W) * 100}%`, top: `${(y(props.data[hover].value) / H) * 100}%` }}>
            <span>{props.data[hover].title ?? props.data[hover].label}</span>
            <strong className="amount">{money(props.data[hover].value, props.currency)}</strong>
          </div>
        )}
      </div>
    </figure>
  )
}

export interface DonutDatum {
  key: string
  label: string
  value: number
  color: string
}

/** Wykres pierścieniowy z legendą (nazwa, kwota, udział) - kolor nigdy nie jest jedynym nośnikiem informacji. */
export function DonutChart(props: { data: DonutDatum[]; currency: string; title: string; centerLabel: string }) {
  const { money, number } = useI18n()
  const [hover, setHover] = useState<string | null>(null)
  const total = props.data.reduce((s, d) => s + d.value, 0)
  const R = 70
  const C = 2 * Math.PI * R
  const gap = props.data.length > 1 ? 2.5 : 0 // odstęp w kolorze tła między segmentami
  let offset = 0
  const active = props.data.find((d) => d.key === hover)
  return (
    <figure className="chart donut">
      <figcaption className="sr-only">{props.title}</figcaption>
      <div className="donut-svg">
        <svg viewBox="0 0 180 180" role="img" aria-label={props.title}>
          <circle cx="90" cy="90" r={R} fill="none" className="donut-track" strokeWidth="22" />
          {total > 0 &&
            props.data.map((d) => {
              const len = (d.value / total) * C
              const dash = Math.max(len - gap, 0.5)
              const el = (
                <circle
                  key={d.key}
                  cx="90"
                  cy="90"
                  r={R}
                  fill="none"
                  stroke={d.color}
                  strokeWidth={hover === d.key ? 26 : 22}
                  strokeDasharray={`${dash} ${C - dash}`}
                  strokeDashoffset={-offset}
                  transform="rotate(-90 90 90)"
                  className="donut-seg"
                  onMouseEnter={() => setHover(d.key)}
                  onMouseLeave={() => setHover(null)}
                />
              )
              offset += len
              return el
            })}
          <text x="90" y="84" textAnchor="middle" className="donut-center-label">
            {active ? active.label : props.centerLabel}
          </text>
          <text x="90" y="106" textAnchor="middle" className="donut-center-value amount">
            {money(active ? active.value : total, props.currency)}
          </text>
        </svg>
      </div>
      <ul className="legend-list">
        {props.data.map((d) => (
          <li key={d.key} className={hover === d.key ? 'hover' : ''} onMouseEnter={() => setHover(d.key)} onMouseLeave={() => setHover(null)}>
            <i className="legend-swatch" style={{ background: d.color }} aria-hidden="true" />
            <span className="legend-name">{d.label}</span>
            <span className="legend-value amount">{money(d.value, props.currency)}</span>
            <span className="legend-share">{total > 0 ? number((d.value / total) * 100) : 0}%</span>
          </li>
        ))}
      </ul>
    </figure>
  )
}

/** Pasek postępu budżetu: zielony, bursztynowy powyżej 85%, czerwony po przekroczeniu. */
export function BudgetBar({ used, budget, currency }: { used: number; budget: number; currency: string }) {
  const { t, money } = useI18n()
  const pct = budget > 0 ? (used / budget) * 100 : 0
  const state = pct > 100 ? 'over' : pct > 85 ? 'near' : 'ok'
  return (
    <div className={`budget budget-${state}`}>
      <div className="budget-head">
        <span>{t('dashboard.budget.label')}</span>
        <span className="amount">
          {money(used, currency)} / {money(budget, currency)}
        </span>
      </div>
      <div className="budget-track" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(Math.min(pct, 100))} aria-label={t('dashboard.budget.label')}>
        <span style={{ width: `${Math.min(pct, 100)}%` }} />
      </div>
      <p className="budget-note">
        {state === 'over'
          ? t('dashboard.budget.over', { amount: money(used - budget, currency) })
          : t('dashboard.budget.left', { amount: money(budget - used, currency) })}
      </p>
    </div>
  )
}
