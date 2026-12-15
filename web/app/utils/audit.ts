import type { AuditLogResponse } from '~/types/api'

/** Label aksi audit (i18n `audit.action.<aksi>`); aksi yang belum dikenal ditampilkan apa adanya. */
export function auditActionLabel(action: string): string {
  return trOr(`audit.action.${action}`, action)
}

export function auditActorLabel(log: AuditLogResponse): string {
  return log.actor_name ?? trOr(`audit.actor.${log.actor_type}`, log.actor_type)
}

const GROUPS = ['auth', 'access', 'user', 'company_member', 'role', 'role_assignment', 'company', 'branch', 'subscription', 'plan_request']
const ADMIN_GROUPS = ['client', 'solution', 'webhook_endpoint', 'plan', 'addon', 'benefit', 'entitlement_override']

/** Filter kelompok aksi; nilai berakhiran titik = semua aksi berawalan itu. */
export function auditGroups(admin = false): { label: string; value: string | undefined }[] {
  const groups = admin ? [...GROUPS, ...ADMIN_GROUPS] : GROUPS
  return [
    { label: tr('audit.group.all'), value: undefined },
    ...groups.map(g => ({ label: tr(`audit.group.${g}`), value: `${g}.` })),
  ]
}
