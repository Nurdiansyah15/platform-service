import type { BenefitResponse } from '~/types/api'

export function formatPrice(price: string, currency: string): string {
  return new Intl.NumberFormat('id-ID', { style: 'currency', currency, maximumFractionDigits: 2, minimumFractionDigits: 0 }).format(Number(price))
}

export function cycleLabel(months: number): string {
  if (months === 1) return 'per bulan'
  if (months === 12) return 'per tahun'
  return `per ${months} bulan`
}

/** Nilai benefit untuk ditampilkan; undefined / null = tidak diberikan. */
export function benefitValueLabel(value: unknown, b?: Pick<BenefitResponse, 'unit'>): string {
  if (value === undefined || value === null) return '—'
  if (value === true) return 'Ya'
  if (value === false) return 'Tidak'
  if (value === -1) return 'Tak terbatas'
  if (typeof value === 'object') return JSON.stringify(value)
  return b?.unit ? `${value} ${b.unit}` : String(value)
}
