// Tipe request/response API platform-service (ditulis manual, mengikuti DTO Go).

export interface ApiEnvelope<T> {
  status: 'success' | 'error'
  status_code: number
  message?: string
  data: T
  meta?: Meta | null
}

export interface ApiErrorBody {
  status: 'error'
  status_code: number
  error_code: string
  errors: string | Record<string, string> | null
}

export interface Meta {
  current_page: number
  per_page: number
  total: number
  total_pages: number
}

export interface Page<T> {
  data: T
  meta: Meta | null
}

export interface PaginationParams {
  page?: number
  limit?: number
  sort_by?: string
  sort_type?: 'asc' | 'desc'
}

// ── Auth ────────────────────────────────────────────────────────────────────
export interface LoginRequest {
  identifier: string
  password: string
  solution: string
}

export interface AuthTokenResponse {
  access_token: string
  token_type: string
  expires_in: number
  access_token_expires_at: string
  refresh_token: string
  refresh_token_expires_at: string
  session_id: string
  company_id: string | null
}

export interface UserResponse {
  id: string
  email: string | null
  phone: string | null
  username: string | null
  name: string
  status: string
  is_platform_admin: boolean
  has_password: boolean
  created_at: string
  updated_at: string
  /** null = email belum terverifikasi. */
  email_verified_at: string | null
  /** Bahasa pilihan (console & email); null = mengikuti bahasa request. */
  locale: 'id' | 'en' | null
}

export interface SolutionSummary {
  id: string
  code: string
  name: string
}

export interface SessionResponse {
  id: string
  solution: SolutionSummary
  company_id: string | null
  /** Cabang aktif sesi (claim bid); null = seluruh company. */
  branch_id: string | null
  expires_at: string
  created_at: string
}

/** GET /auth/branches — cabang yang boleh dipilih sebagai cabang aktif sesi. */
export interface SessionBranches {
  all_branches: boolean
  active_branch_id: string | null
  branches: { id: string; code: string; name: string }[]
}

export interface MeResponse {
  user: UserResponse
  session: SessionResponse
}

export interface SelectableCompany {
  id: string
  name: string
  slug: string
  status: string
  is_active: boolean
  /** Company yang terakhir dipilih user; saran. */
  is_last: boolean
  /** Solution mewajibkan langganan; company belum dapat dipilih. */
  subscription_required: boolean
}

// ── SSO & apps ──────────────────────────────────────────────────────────────
/** Shortcut solution (GET /auth/apps). */
export interface AppResponse {
  id: string
  code: string
  name: string
  description: string | null
  icon_url: string | null
  launch_url: string
  is_current: boolean
  /** Solution mewajibkan langganan dan company belum berlangganan. */
  subscription_required: boolean
}

export interface AuthorizeRequest {
  solution: string
  redirect_uri: string
  code_challenge: string
  code_challenge_method: 'S256'
  state?: string
  company_id?: string
}

export interface AuthorizeResponse {
  redirect_to: string
  code: string
  expires_at: string
}

// ── Solution ────────────────────────────────────────────────────────────────
export interface SolutionResponse {
  id: string
  code: string
  name: string
  description: string | null
  status: 'active' | 'inactive'
  permission_catalog_version: string | null
  /** Halaman awal solution di launcher / menu apps. */
  auto_subscribe: boolean
  access_mode: 'open' | 'subscription'
  launch_url: string | null
  icon_url: string | null
  /** Allowlist redirect_uri SSO (dicocokkan persis). */
  redirect_uris: string[]
  created_at: string
  updated_at: string
}

export interface CreateSolutionRequest {
  code: string
  name: string
  description?: string | null
  status?: 'active' | 'inactive'
  launch_url?: string
  icon_url?: string
  redirect_uris?: string[]
}

/** "" / [] mengosongkan tautan aplikasi. */
export interface UpdateSolutionRequest {
  name?: string
  description?: string
  status?: 'active' | 'inactive'
  launch_url?: string
  icon_url?: string
  redirect_uris?: string[]
  auto_subscribe?: boolean
}

export interface GateCompanyResponse {
  id: string
  name: string
  slug: string
  role_users: number
  sessions: number
  ever_subscribed: boolean
}

export interface GatePreviewResponse {
  access_mode: SolutionResponse['access_mode']
  default_plan_id: string | null
  companies_total: number
  blocked_total: number
  blocked: GateCompanyResponse[]
}

export interface EnrollResponse {
  dry_run: boolean
  enrolled: number
  companies: GateCompanyResponse[]
  failed: { company_id: string; company_name: string; error_code: string }[]
}

export interface AdminSummary {
  users: { active: number; inactive: number; suspended: number; admins: number }
  companies: { active: number; suspended: number; closed: number }
  solutions: { active: number; inactive: number }
  active_clients: number
}

export interface ListSolutionQuery extends PaginationParams {
  status?: string
  search?: string
}

// ── Solution Client ─────────────────────────────────────────────────────────
export interface SolutionClientResponse {
  id: string
  solution_id: string
  name: string
  client_id: string
  scopes: string[]
  status: 'active' | 'revoked'
  last_used_at: string | null
  created_at: string
  updated_at: string
  revoked_at: string | null
}

/** Dikembalikan saat create / rotate-secret; secret hanya terlihat sekali. */
export interface SolutionClientWithSecretResponse extends SolutionClientResponse {
  client_secret: string
}

export interface CreateSolutionClientRequest {
  name: string
  scopes: string[]
}

export interface UpdateSolutionClientRequest {
  name?: string
  scopes?: string[]
}

// ── Webhook ─────────────────────────────────────────────────────────────────
export interface WebhookResponse {
  id: string
  solution_id: string
  url: string
  event_types: string[]
  status: 'active' | 'disabled'
  created_at: string
  updated_at: string
}

export interface WebhookWithSecretResponse extends WebhookResponse {
  secret: string
}

export interface WebhookTestResponse {
  success: boolean
  status_code: number | null
  error: string | null
  duration_ms: number
}

export interface WebhookDeliveryResponse {
  id: string
  webhook_id: string
  event_id: string
  event_type: string
  company_id: string | null
  status: 'pending' | 'success' | 'failed' | 'dead'
  attempt_count: number
  next_attempt_at: string | null
  last_response_code: number | null
  last_error: string | null
  delivered_at: string | null
  occurred_at: string
  created_at: string
}

export interface EventTypeResponse {
  type: string
  /** false = terdaftar di katalog tetapi belum pernah ditulis platform. */
  emitted: boolean
}

/** Scope service yang dikenal platform (spec §2.8). */
export const SERVICE_SCOPES = [
  'users:read',
  'users:write',
  'org:read',
  'org:write',
  'authz:check',
  'roles:write',
  'entitlements:read',
  'usage:write',
  'catalog:sync',
  'events:read',
  'license:read',
  'org:import',
] as const

// ── Impor solution ──────────────────────────────────────────────────────────
export type ImportStatus = 'applied' | 'completed' | 'reverted'

export interface ImportListItem {
  import_id: string
  status: ImportStatus
  company_id: string
  mode: 'create' | 'merge'
  source_system: string
  source_instance: string
  company_ref: string
  run: number
  bundle_hash: string
  exported_at: string
  created_at: string
  updated_at: string
  completed_at: string | null
  reverted_at: string | null
}

export interface ImportFieldError {
  path: string
  code: string
}

/** Detail impor (run terakhir). counts: jenis entitas → aksi → jumlah. */
export interface ImportResponse extends ImportListItem {
  counts: Record<string, Record<string, number>>
  warnings: ImportFieldError[]
  refs: Record<'company' | 'branches' | 'roles' | 'users', Record<string, string | null>>
  revert_counts?: Record<string, number>
}

export interface ImportRefItem {
  entity_type: 'company' | 'branch' | 'role' | 'user' | 'assignment'
  external_ref: string
  platform_id: string
  origin: 'created' | 'matched'
  created_at: string
  updated_at: string
}

// ── Company & Organization ──────────────────────────────────────────────────
export interface CompanyResponse {
  id: string
  name: string
  slug: string
  status: string
  created_at: string
  updated_at: string
  /** Jumlah member active (hanya diisi di list). */
  member_count?: number
}

export interface CompanySummary {
  members: { active: number; invited: number; suspended: number; inactive: number }
  branches: number
  custom_roles: number
  role_assignments: number
}

export interface MemberCandidate {
  id: string
  name: string
  email: string | null
  username: string | null
}

export interface CreateCompanyRequest {
  name: string
  slug: string
}

export type CompanyStatus = 'active' | 'suspended' | 'closed'

/** Field yang tidak dikirim tidak diubah. `status` hanya boleh diubah platform admin. */
export interface UpdateCompanyRequest {
  name?: string
  slug?: string
  status?: CompanyStatus
}

export interface ListCompanyQuery extends PaginationParams {
  status?: string
  search?: string
}

export interface CompanyMemberResponse {
  company_id: string
  user_id: string
  email: string | null
  phone: string | null
  username: string | null
  name: string
  status: string
  joined_at: string
  /** Jumlah role assignment di company (hanya diisi di list). */
  role_count?: number
  /** Batas waktu undangan (hanya saat invited). */
  invitation_expires_at: string | null
  /** false = akun belum diaktivasi. */
  has_password: boolean
}

export interface ActivationResponse {
  delivery: 'link' | 'email'
  link: string | null
  expires_at: string
}

export interface MemberActivationResponse extends CompanyMemberResponse {
  activation: ActivationResponse | null
}

export interface InvitationResponse {
  company: { id: string; name: string; slug: string }
  invited_by: string | null
  invited_at: string | null
  expires_at: string | null
  expired: boolean
}

export interface AddCompanyMemberRequest {
  user_id?: string
  email?: string
  phone?: string
  username?: string
  status?: 'active' | 'invited'
}

export type MemberStatus = 'active' | 'invited' | 'suspended' | 'inactive'

/** `inactive` = member dikeluarkan (role assignment di company ikut dihapus). */
export interface UpdateCompanyMemberRequest {
  status: MemberStatus
}

export interface BranchResponse {
  id: string
  company_id: string
  name: string
  code: string
  status: string
  created_at: string
  updated_at: string
}

export interface UpdateOrgUnitRequest {
  name?: string
  code?: string
  status?: 'active' | 'inactive'
}

export interface CreateOrgUnitRequest {
  name: string
  code: string
  status?: 'active' | 'inactive'
}

// ── Users ───────────────────────────────────────────────────────────────────
export type UserStatus = 'active' | 'inactive' | 'suspended'

export interface CreateUserRequest {
  email?: string
  phone?: string
  username?: string
  name: string
  password?: string
  status?: UserStatus
  is_platform_admin?: boolean
}

export interface ListUserQuery extends PaginationParams {
  status?: UserStatus
  is_platform_admin?: boolean
  search?: string
}

/** Field yang tidak dikirim tidak diubah. `password` = reset password oleh admin. */
export interface UpdateUserRequest {
  email?: string
  phone?: string
  username?: string
  name?: string
  password?: string
  is_platform_admin?: boolean
}

export interface UserMembership {
  company_id: string
  company_name: string
  company_slug: string
  company_status: string
  member_status: MemberStatus
  joined_at: string
}

export interface UserDetailResponse extends UserResponse {
  memberships: UserMembership[]
}

/** Ganti password wajib menyertakan `current_password`. */
export interface UpdateMeRequest {
  name?: string
  /** Aktif setelah dikonfirmasi lewat tautan ke alamat baru. */
  email?: string
  phone?: string
  username?: string
  password?: string
  current_password?: string
  /** Bahasa pilihan; '' = dihapus. */
  locale?: 'id' | 'en' | ''
}

export interface UpdateMeResponse extends UserResponse {
  pending_email: string | null
}

// ── Roles & Permissions ─────────────────────────────────────────────────────
export interface RoleResponse {
  id: string
  solution_id: string
  company_id: string | null
  code: string
  name: string
  description: string | null
  is_system: boolean
  scope: 'system' | 'global' | 'company'
  created_at: string
  updated_at: string
  permission_count: number
  member_count: number
}

export interface UpdateRoleRequest {
  name?: string
  description?: string
}

export interface RoleHolder {
  assignment_id: string
  user_id: string
  name: string
  email: string | null
  phone: string | null
  username: string | null
  scope_values: Record<string, string>
  scope_labels: Record<string, string>
  scopes: AssignmentScope[]
  created_at: string
}

/** Satu nilai scope assignment beserta nama tampilannya. */
export interface AssignmentScope {
  type: string
  type_name: string
  value: string
  name: string
}

export interface CreateRoleRequest {
  code: string
  name: string
  description?: string | null
}

export interface PermissionGroupAncestor {
  code: string
  name: string
  sort_order: number
}

export interface PermissionGroupRef extends PermissionGroupAncestor {
  /** Leluhur grup dari root sampai induk langsung (kosong = grup root). */
  parents: PermissionGroupAncestor[]
}

export interface RolePermissionResponse {
  id: string
  code: string
  name: string
  description: string | null
  status: string
  group: PermissionGroupRef | null
  /** Scope tempat permission berlaku untuk role ini: company | branch | scope type custom. */
  scope_type: string
}

export interface PermissionResponse {
  id: string
  solution_id: string
  code: string
  name: string
  description: string | null
  status: 'active' | 'deprecated'
  /** sync = dikelola sync katalog (read-only di platform); manual = dibuat platform admin. */
  source: 'sync' | 'manual'
  /** null = tanpa grup (UI mengelompokkan by prefix code). */
  group: PermissionGroupRef | null
  /** Level tempat permission boleh dipasang di role; kosong = semua level. */
  allowed_scopes: string[]
  created_at: string
  updated_at: string
}

export interface ListPermissionQuery extends PaginationParams {
  status?: string
  search?: string
  /** Code group; '-' = tanpa grup. */
  group?: string
  source?: 'sync' | 'manual'
}

export interface CreatePermissionRequest {
  code: string
  name: string
  description?: string | null
  group?: string | null
  allowed_scopes?: string[]
}

/** Hanya permission manual. description / group '' = dikosongkan; status deprecated = hapus. */
export interface UpdatePermissionRequest {
  name?: string
  description?: string
  group?: string
  /** [] = semua level. */
  allowed_scopes?: string[]
  status?: 'active' | 'deprecated'
}

export interface PermissionGroupResponse {
  id: string
  /** Grup induk (null = root). Maksimal 3 tingkat. */
  parent_id: string | null
  parent: string | null
  code: string
  name: string
  description: string | null
  sort_order: number
  status: 'active' | 'deprecated'
  source: 'sync' | 'manual'
}

export interface CreatePermissionGroupRequest {
  code: string
  name: string
  description?: string | null
  sort_order?: number
  /** Code grup induk yang aktif (opsional). */
  parent?: string
}

/** Hanya group manual. description '' = dikosongkan; status deprecated = hapus. */
export interface UpdatePermissionGroupRequest {
  name?: string
  description?: string
  sort_order?: number
  /** Code grup induk; '' = pindah ke root. */
  parent?: string
  status?: 'active' | 'deprecated'
}

export interface ScopeTypeResponse {
  /** Kosong untuk built-in (company / branch). */
  id: string
  code: string
  name: string
  description: string | null
  /** '' untuk company; 'company' | 'branch' untuk lainnya. */
  parent: '' | 'company' | 'branch'
  builtin: boolean
  sort_order: number
  status: 'active' | 'deprecated'
  source: 'builtin' | 'sync' | 'manual'
}

export interface CreateScopeTypeRequest {
  code: string
  name: string
  description?: string | null
  parent?: 'company' | 'branch'
  sort_order?: number
}

/** Hanya scope type manual. description '' = dikosongkan; status deprecated = hapus. */
export interface UpdateScopeTypeRequest {
  name?: string
  description?: string
  parent?: 'company' | 'branch'
  sort_order?: number
  status?: 'active' | 'deprecated'
}

export interface ReplaceRolePermissionsRequest {
  permissions: { code: string; scope_type?: string }[]
}

export interface SyncPermissionsRequest {
  version: string
  scope_types?: { code: string; name: string; description?: string | null; parent?: 'company' | 'branch' }[]
  groups?: { code: string; name: string; description?: string | null }[]
  permissions: { code: string; name: string; description?: string | null; group?: string | null; allowed_scopes?: string[] }[]
}

export interface SyncCounts {
  created: number
  updated: number
  reactivated: number
  deprecated: number
  unchanged: number
}

export interface SyncPermissionsResponse {
  version: string
  changed: boolean
  created: number
  updated: number
  reactivated: number
  deprecated: number
  unchanged: number
  groups: SyncCounts
  scope_types: SyncCounts
}

// ── Authorization ───────────────────────────────────────────────────────────
export interface CreateRoleAssignmentRequest {
  role_id: string
  /** Nilai untuk setiap scope_type non-company yang dipakai permission role. */
  scope_values?: Record<string, string>
  /** Nama tampilan opsional untuk nilai scope custom. */
  scope_labels?: Record<string, string>
}

export interface RoleAssignmentResponse {
  id: string
  company_id: string
  user_id: string
  role_id: string
  role_code: string
  solution_id: string
  scope_values: Record<string, string>
  scope_labels: Record<string, string>
  created_at: string
}

/** Assignment beserta info role & scope (GET .../role-assignments). */
export interface RoleAssignmentDetail {
  id: string
  company_id: string
  user_id: string
  role_id: string
  role_code: string
  role_name: string
  role_is_global: boolean
  solution_id: string
  solution_code: string
  scope_values: Record<string, string>
  scope_labels: Record<string, string>
  scopes: AssignmentScope[]
  /** scope_type unik permission role saat ini — dasar level role.assign untuk mencabut. */
  role_scope_types: string[]
  created_at: string
}

export interface EffectivePermission {
  permission: string
  name: string
  group: PermissionGroupRef | null
  grants: { role_code: string; scope_type: string; scope_id: string }[]
}

// ── Error klien ─────────────────────────────────────────────────────────────
export interface AppError {
  status: number
  code: string
  message: string
  fields: Record<string, string>
  /** Isi errors apa adanya bila terstruktur. */
  details?: unknown
}

// ── Audit ───────────────────────────────────────────────────────────────────
export type AuditActorType = 'user' | 'admin' | 'service' | 'system' | 'anonymous'

/** Di log company, identitas & alamat platform admin selalu null. */
export interface AuditLogResponse {
  id: number
  action: string
  actor_type: AuditActorType
  actor_id: string | null
  actor_name: string | null
  company_id: string | null
  solution_id: string | null
  target_type: string | null
  target_id: string | null
  target_name: string | null
  metadata: Record<string, unknown>
  ip: string | null
  user_agent: string | null
  request_id: string | null
  created_at: string
}

export type BenefitValueType = 'boolean' | 'integer' | 'decimal' | 'string' | 'json'

export interface BenefitResponse {
  id: string
  solution_id: string
  code: string
  name: string
  description: string | null
  value_type: BenefitValueType
  aggregation_strategy: string
  unit: string | null
  metering: string
  usage_reset: string
  usage_source: string
  enforcement: BenefitEnforcement
  source: 'sync' | 'manual'
  status: 'active' | 'deprecated'
  group_name: string | null
  sort_order: number
}

/** report: batas hanya dilaporkan; hard: platform menolak melewati batas (hanya platform.branches). */
export type BenefitEnforcement = 'report' | 'hard'

/** Cabang company beserta keadaannya di satu solution (GET .../solutions/{id}/branches). */
export interface SolutionBranchResponse {
  branch_id: string
  company_id: string
  name: string
  code: string
  status: 'active' | 'inactive'
  active: boolean
  activated_at: string | null
  activated_by: string | null
  /** Solution membatasi cabang aktif; false = semua cabang aktif. */
  limited: boolean
}

export interface AssignedBenefitResponse {
  benefit_id: string
  code: string
  value: unknown
}

export interface PlanCycleResponse {
  id: string
  code: string
  months: number
  price: string
  is_active: boolean
}

export interface PlanResponse {
  id: string
  solution_id: string
  code: string
  name: string
  description: string | null
  currency: string
  price_model: 'flat' | 'per_unit' | 'custom'
  unit_benefit_id: string | null
  trial_days: number
  is_active: boolean
  is_public: boolean
  self_service: boolean
  is_default: boolean
  is_featured: boolean
  sort_order: number
  cycles: PlanCycleResponse[]
}

export interface AddonResponse {
  id: string
  solution_id: string
  code: string
  name: string
  description: string | null
  price: string
  currency: string
  billing_cycle: 'monthly' | 'yearly'
  is_active: boolean
}

export interface ApplyPlanResponse {
  dry_run: boolean
  subscriptions: number
  changed: number
  reduced_count: number
  reduced: {
    subscription_id: string
    company_id: string
    company_name: string
    benefits: { code: string, from: unknown, to: unknown }[]
  }[]
}

export interface SubscriptionResponse {
  id: string
  company_id: string
  company_name: string
  solution_id: string
  solution_code: string
  solution_name: string
  plan_id: string
  plan_code: string
  plan_name: string
  status: 'trialing' | 'active' | 'past_due' | 'canceled' | 'expired'
  billing_cycle: string
  current_period_start: string | null
  current_period_end: string | null
  price_at_purchase: string
  currency: string
  trial_ends_at: string | null
  convert_after_trial: boolean
  auto_renew: boolean
  cancel_at_period_end: boolean
  canceled_at: string | null
  paused_at: string | null
  custom_price: string | null
  scheduled_change: { plan_id: string, plan_code: string, plan_name: string, billing_cycle: string, effective_at: string } | null
  note: string | null
  created_at: string
}

export interface PlanRequestResponse {
  id: string
  company_id: string
  company_name: string
  solution_id: string
  solution_name: string
  plan_id: string
  plan_name: string
  cycle: string
  months: number
  price: string
  currency: string
  status: 'pending' | 'approved' | 'rejected' | 'canceled'
  note: string | null
  requested_by_name: string
  decision_note: string | null
  decided_at: string | null
  created_at: string
}

export interface CompanySubscriptionResponse {
  subscription: SubscriptionResponse | null
  trial_available: boolean
  pending_request: PlanRequestResponse | null
}

export interface UsageExceedsItem { benefit: string, used: string, limit: string }

export interface PlanBenefitItem {
  benefit_id: string
  code: string
  name: string
  unit: string | null
  value: unknown
}

export interface CompanyPlanResponse extends PlanResponse {
  benefits: PlanBenefitItem[]
  action: 'current' | 'subscribe' | 'change' | 'request' | 'unavailable'
  effective: 'now' | 'period_end' | null
  trial_available: boolean
  exceeds: UsageExceedsItem[]
}

export interface UsageItemResponse {
  benefit_code: string
  name: string
  unit: string | null
  usage_source: string
  /** hard: batas ditegakkan platform (cabang aktif solution). */
  enforcement: BenefitEnforcement
  granted: boolean
  unlimited: boolean
  limit: string | null
  used: string
  remaining: string | null
  limit_reached: boolean
}

export interface SubscriptionAddonResponse {
  id: string
  addon_id: string
  addon_code: string
  addon_name: string
  quantity: number
  unit_price_at_purchase: string
  currency: string
  status: 'active' | 'canceled'
}

export interface OverrideResponse {
  benefit_id: string
  benefit_code: string
  name: string
  value: unknown
  reason: string
  expires_at: string | null
  active: boolean
}
