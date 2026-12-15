import type { BenefitResponse } from '~/types/api'

export function formatPrice(price: string, currency: string): string {
  return new Intl.NumberFormat(intlLocale(), { style: 'currency', currency, maximumFractionDigits: 2, minimumFractionDigits: 0 }).format(Number(price))
}

export function cycleLabel(months: number): string {
  if (months === 1) return tr('catalog.perMonth')
  if (months === 12) return tr('catalog.perYear')
  return tr('catalog.perMonths', { months })
}

/** Nilai benefit untuk ditampilkan; undefined / null = tidak diberikan. */
export function benefitValueLabel(value: unknown, b?: Pick<BenefitResponse, 'unit'>): string {
  if (value === undefined || value === null) return '—'
  if (value === true) return tr('common.yes')
  if (value === false) return tr('common.no')
  if (value === -1) return tr('catalog.unlimited')
  if (typeof value === 'object') return JSON.stringify(value)
  return b?.unit ? `${value} ${b.unit}` : String(value)
}

/** Daftar pemakaian yang tidak muat dari error 409 ganti plan; kosong bila bukan error itu. */
export function usageExceedsOf(err: unknown): { benefit: string, used: string, limit: string }[] {
  const b = (err as { details?: { benefits?: unknown } } | null)?.details?.benefits
  return Array.isArray(b) ? b : []
}

export function usageExceedsText(items: { benefit: string, used: string, limit: string }[]): string {
  return items.map(i => tr('catalog.usageExceeds', i)).join('; ')
}
