/**
 * Akses halaman dokumentasi (/docs): platform admin, atau pemegang permission `docs.read`
 * (katalog console, AdminOnly) di company aktif. Hanya gerbang UI — konten docs dan
 * openapi.json tetap bagian dari bundle statis.
 */
export function useDocsAccess() {
  const auth = useAuthStore()
  const perms = useCompanyPermissions(() => auth.activeCompanyId)
  const loaded = computed(() => auth.isPlatformAdmin || !auth.activeCompanyId || perms.loaded.value)
  const allowed = computed(() => auth.isPlatformAdmin || (!!auth.activeCompanyId && perms.can('docs.read')))
  return { loaded, allowed }
}
