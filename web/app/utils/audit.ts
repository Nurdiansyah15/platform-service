import type { AuditLogResponse } from '~/types/api'

const ACTIONS: Record<string, string> = {
  'auth.login': 'Login',
  'auth.sso_login': 'Login lewat SSO',
  'auth.login_failed': 'Login gagal',
  'auth.login_locked': 'Login ditolak (terkunci)',
  'auth.refresh_token_reused': 'Refresh token dipakai ulang',
  'auth.client_failed': 'Kredensial client salah',
  'access.denied': 'Akses ditolak',
  'user.created': 'Akun dibuat',
  'user.status_changed': 'Status akun diubah',
  'user.platform_admin_changed': 'Hak platform admin diubah',
  'user.password_changed': 'Password diubah',
  'user.password_check_failed': 'Password lama salah',
  'user.password_reset_issued': 'Tautan reset password dibuat',
  'user.activation_issued': 'Tautan aktivasi dibuat',
  'user.identifiers_changed': 'Login akun diubah',
  'user.email_change_requested': 'Ganti email diminta',
  'user.email_verified': 'Email diverifikasi',
  'user.sessions_revoked': 'Sesi dicabut',
  'company.created': 'Company dibuat',
  'company.updated': 'Company diubah',
  'branch.created': 'Cabang dibuat',
  'branch.updated': 'Cabang diubah',
  'branch.deleted': 'Cabang dihapus',
  'company_member.added': 'Anggota ditambahkan / diundang',
  'company_member.updated': 'Status anggota diubah',
  'company_member.removed': 'Anggota dikeluarkan',
  'role.created': 'Role dibuat',
  'role.updated': 'Role diubah',
  'role.deleted': 'Role dihapus',
  'role.permissions_changed': 'Permission role diubah',
  'role_assignment.created': 'Role diberikan',
  'role_assignment.deleted': 'Role dicabut',
  'subscription.created': 'Subscription dibuat',
  'subscription.updated': 'Ketentuan subscription diubah',
  'subscription.renewed': 'Subscription diperpanjang',
  'subscription.plan_changed': 'Plan diubah',
  'subscription.status_changed': 'Status subscription diubah',
  'subscription_addon.added': 'Add-on ditambahkan',
  'subscription_addon.updated': 'Jumlah add-on diubah',
  'subscription_addon.removed': 'Add-on dilepas',
  'client.created': 'Client dibuat',
  'client.updated': 'Client diubah',
  'client.revoked': 'Client dicabut',
  'client.secret_rotated': 'Secret client diganti',
  'solution.created': 'Solution dibuat',
  'solution.updated': 'Solution diubah',
  'webhook_endpoint.created': 'Webhook dibuat',
  'webhook_endpoint.updated': 'Webhook diubah',
  'webhook_endpoint.deleted': 'Webhook dihapus',
  'webhook_endpoint.secret_rotated': 'Secret webhook diganti',
  'plan.created': 'Plan dibuat',
  'plan.updated': 'Plan diubah',
  'plan.archived': 'Plan diarsipkan',
  'plan.benefits_changed': 'Benefit plan diubah',
  'plan.applied': 'Benefit plan diterapkan ke langganan',
  'addon.created': 'Add-on dibuat',
  'addon.updated': 'Add-on diubah',
  'addon.archived': 'Add-on diarsipkan',
  'addon.benefits_changed': 'Benefit add-on diubah',
  'benefit.created': 'Benefit dibuat',
  'benefit.updated': 'Benefit diubah',
  'entitlement_override.set': 'Penyesuaian benefit dipasang',
  'entitlement_override.removed': 'Penyesuaian benefit dilepas',
  'benefit.catalog_synced': 'Katalog benefit diselaraskan',
  'webhook_endpoint.delivery_retried': 'Pengiriman webhook diulang',
}

export function auditActionLabel(action: string): string {
  return ACTIONS[action] ?? action
}

const ACTORS: Record<string, string> = {
  user: 'User', admin: 'Platform admin', service: 'Aplikasi', system: 'Sistem', anonymous: 'Belum login',
}

export function auditActorLabel(log: AuditLogResponse): string {
  return log.actor_name ?? ACTORS[log.actor_type] ?? log.actor_type
}

/** Filter kelompok aksi; akhiran titik = semua aksi berawalan itu. */
export const AUDIT_GROUPS = [
  { label: 'Semua aksi', value: undefined as string | undefined },
  { label: 'Login & sesi', value: 'auth.' },
  { label: 'Akses ditolak', value: 'access.' },
  { label: 'Akun', value: 'user.' },
  { label: 'Anggota', value: 'company_member.' },
  { label: 'Role', value: 'role.' },
  { label: 'Pemberian role', value: 'role_assignment.' },
  { label: 'Company', value: 'company.' },
  { label: 'Cabang', value: 'branch.' },
]
export const AUDIT_ADMIN_GROUPS = [
  ...AUDIT_GROUPS,
  { label: 'Client', value: 'client.' },
  { label: 'Solution', value: 'solution.' },
  { label: 'Webhook', value: 'webhook_endpoint.' },
  { label: 'Subscription', value: 'subscription.' },
  { label: 'Plan', value: 'plan.' },
  { label: 'Add-on', value: 'addon.' },
  { label: 'Benefit', value: 'benefit.' },
  { label: 'Penyesuaian benefit', value: 'entitlement_override.' },
]
