type BadgeColor = 'success' | 'warning' | 'error' | 'neutral' | 'info' | 'primary'

interface StatusMeta {
  label: string
  color: BadgeColor
}

/**
 * Satu sumber warna status untuk semua entitas (user, company, member, branch, solution, client).
 * Label di i18n `status.<kode>`.
 */
const STATUS_COLOR: Record<string, BadgeColor> = {
  active: 'success',
  invited: 'info',
  inactive: 'neutral',
  suspended: 'warning',
  closed: 'error',
  revoked: 'error',
  disabled: 'neutral',
  pending: 'info',
  success: 'success',
  failed: 'warning',
  dead: 'error',
  trialing: 'info',
  past_due: 'warning',
  canceled: 'neutral',
  expired: 'error',
  waiting: 'info',
  approved: 'success',
  rejected: 'error',
  deprecated: 'warning',
  applied: 'info',
  completed: 'success',
  reverted: 'neutral',
}

export function statusMeta(status?: string | null): StatusMeta {
  const code = status ?? ''
  const color = STATUS_COLOR[code]
  if (!color) return { label: code || '—', color: 'neutral' }
  return { label: tr(`status.${code}`), color }
}

export function statusOptions(statuses: string[], allLabel?: string) {
  return [
    { label: allLabel ?? tr('status.all'), value: undefined as string | undefined },
    ...statuses.map(s => ({ label: statusMeta(s).label, value: s as string | undefined })),
  ]
}
