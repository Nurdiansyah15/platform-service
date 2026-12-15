import type { MaybeRefOrGetter } from 'vue'
import type { EffectivePermission } from '~/types/api'

/** Permission platform untuk administrasi company (katalog solution console). */
export type CompanyAdminPermission = 'company.manage' | 'member.manage' | 'branch.manage' | 'role.manage' | 'role.assign' | 'audit.read' | 'subscription.manage'

/**
 * Permission katalog console. `docs.read` (AdminOnly) bukan hak administrasi company: tidak
 * dimiliki role company_admin dan tidak dihitung di PLATFORM_PERMISSIONS.
 */
export type PlatformPermission = CompanyAdminPermission | 'docs.read'

export const PLATFORM_PERMISSIONS: CompanyAdminPermission[] = ['company.manage', 'member.manage', 'branch.manage', 'role.manage', 'role.assign', 'audit.read', 'subscription.manage']

/**
 * Permission platform user di company yang sedang dibuka, untuk menyembunyikan aksi tulis
 * yang pasti ditolak API. Platform admin selalu boleh. Dimuat dari effective-permissions
 * solution console (solution sesi console) dan di-cache per company.
 */
export function useCompanyPermissions(target?: MaybeRefOrGetter<string | null | undefined>) {
  const auth = useAuthStore()
  const api = useApi()
  const route = useRoute()
  // Kunci cache `userId:companyId`: ganti akun di tab yang sama tidak mewarisi permission
  // user sebelumnya. Dikosongkan juga oleh auth.clear() (logout).
  const cache = useState<Record<string, EffectivePermission[]>>('company-permissions', () => ({}))
  // Tanpa argumen: company dari route `/companies/[companyId]/**`.
  const companyId = computed(() => String((target === undefined ? route.params.companyId : toValue(target)) ?? ''))
  const canAccess = computed(() => auth.isPlatformAdmin || (!!companyId.value && auth.activeCompanyId === companyId.value))
  const ctx = { companyId, canAccess }
  const key = computed(() => `${auth.user?.id ?? ''}:${companyId.value}`)
  const loaded = computed(() => auth.isPlatformAdmin || !!cache.value[key.value])

  async function load(force = false) {
    const cid = ctx.companyId.value
    const userId = auth.user?.id
    const solutionId = auth.solution?.id
    if (auth.isPlatformAdmin || !cid || !userId || !solutionId || !ctx.canAccess.value) return
    const k = `${userId}:${cid}`
    if (!force && cache.value[k]) return
    try {
      const res = await api.get<EffectivePermission[]>(`/api/v1/companies/${cid}/users/${userId}/effective-permissions`, {
        query: { solution_id: solutionId },
      })
      cache.value = { ...cache.value, [k]: res.data }
    } catch {
      cache.value = { ...cache.value, [k]: [] }
    }
  }

  /** Permission di level company (berlaku juga untuk semua cabang). */
  function can(permission: PlatformPermission) {
    if (auth.isPlatformAdmin) return true
    const p = cache.value[key.value]?.find(e => e.permission === permission)
    return !!p?.grants.some(g => g.scope_type === 'company')
  }

  /** Permission di cabang tertentu (assignment level company atau cabang itu). */
  function canInBranch(permission: PlatformPermission, branchId: string) {
    if (can(permission)) return true
    const p = cache.value[key.value]?.find(e => e.permission === permission)
    return !!p?.grants.some(g => g.scope_type === 'branch' && g.scope_id === branchId)
  }

  /** Punya permission di scope mana pun (mis. untuk menampilkan menu). */
  function canAny(permission: PlatformPermission) {
    if (auth.isPlatformAdmin) return true
    return !!cache.value[key.value]?.some(e => e.permission === permission && e.grants.length)
  }

  /**
   * Pemegang seluruh permission platform di level company (mis. role Admin company). Hanya
   * mereka yang boleh mengelola / memberi role milik solution console (anti eskalasi).
   */
  const isCompanyAdmin = computed(() => PLATFORM_PERMISSIONS.every(p => can(p)))

  /** Tidak punya permission platform untuk menulis → company hanya bisa dilihat. */
  const readOnly = computed(() => loaded.value && !PLATFORM_PERMISSIONS.some(p => p !== 'audit.read' && canAny(p)))

  /** Punya permission platform apa pun → boleh masuk halaman kelola company. */
  const canManage = computed(() => PLATFORM_PERMISSIONS.some(p => canAny(p)))

  /** Role milik solution console berisi permission platform. */
  function isConsoleSolution(solutionId?: string | null) {
    return !!solutionId && solutionId === auth.solution?.id
  }

  watch([() => ctx.companyId.value, () => auth.sessionId, () => ctx.canAccess.value, () => auth.user?.id], () => load(), { immediate: true })

  return { loaded, load, can, canInBranch, canAny, canManage, isCompanyAdmin, readOnly, isConsoleSolution }
}
