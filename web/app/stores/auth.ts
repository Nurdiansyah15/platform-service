import type { SelectableCompany, AuthTokenResponse, MeResponse, SessionBranches, UserResponse } from '~/types/api'

const REFRESH_KEY = 'pc.refresh'

export const useAuthStore = defineStore('auth', () => {
  const accessToken = ref<string | null>(null)
  const refreshToken = ref<string | null>(null)
  const sessionId = ref<string | null>(null)
  const me = ref<MeResponse | null>(null)
  const companies = ref<SelectableCompany[]>([])
  // Cabang yang boleh dipilih sebagai cabang aktif sesi (company aktif).
  const branches = ref<SessionBranches['branches']>([])
  const ready = ref(false)
  // Cache permission platform per user+company (useCompanyPermissions); dikosongkan saat logout.
  const permissionCache = useState<Record<string, unknown>>('company-permissions', () => ({}))

  const isAuthenticated = computed(() => !!accessToken.value && !!me.value)
  const user = computed<UserResponse | null>(() => me.value?.user ?? null)
  const isPlatformAdmin = computed(() => me.value?.user.is_platform_admin ?? false)
  const activeCompanyId = computed(() => me.value?.session.company_id ?? null)
  const activeCompany = computed(
    () => companies.value.find(c => c.id === activeCompanyId.value) ?? null,
  )
  const solution = computed(() => me.value?.session.solution ?? null)
  const hasCompany = computed(() => !!activeCompanyId.value)
  // Cabang aktif (claim bid); null = seluruh company. Diteruskan ke solution saat dibuka dari launcher.
  const activeBranchId = computed(() => me.value?.session.branch_id ?? null)
  const activeBranch = computed(() => branches.value.find(b => b.id === activeBranchId.value) ?? null)

  function applyTokens(t: AuthTokenResponse) {
    accessToken.value = t.access_token
    refreshToken.value = t.refresh_token
    sessionId.value = t.session_id
    if (import.meta.client) localStorage.setItem(REFRESH_KEY, t.refresh_token)
  }

  function clear() {
    accessToken.value = null
    refreshToken.value = null
    sessionId.value = null
    me.value = null
    companies.value = []
    branches.value = []
    permissionCache.value = {}
    if (import.meta.client) localStorage.removeItem(REFRESH_KEY)
  }

  async function login(identifier: string, password: string, solutionCode: string) {
    const res = await apiFetch<AuthTokenResponse>('/api/v1/auth/login', {
      method: 'POST',
      body: { identifier, password, solution: solutionCode },
    })
    applyTokens(res.data)
    await Promise.all([loadMe(), loadCompanies(), loadBranches()])
    return res.data
  }

  // Satu refresh berjalan sekaligus: 401 paralel menunggu hasil refresh yang sama
  // (refresh token dirotasi, jadi refresh kedua dengan token lama akan gagal).
  let refreshing: Promise<boolean> | null = null

  function tryRefresh(): Promise<boolean> {
    refreshing ??= doRefresh().finally(() => {
      refreshing = null
    })
    return refreshing
  }

  async function doRefresh(): Promise<boolean> {
    const token = refreshToken.value ?? (import.meta.client ? localStorage.getItem(REFRESH_KEY) : null)
    if (!token) return false
    try {
      const res = await apiFetch<AuthTokenResponse>('/api/v1/auth/refresh', {
        method: 'POST',
        body: { refresh_token: token },
      })
      applyTokens(res.data)
      // Company aktif bisa dilepas server (member dikeluarkan / company dinonaktifkan).
      if (me.value && (res.data.company_id ?? null) !== activeCompanyId.value) {
        await Promise.all([loadMe(), loadCompanies(), loadBranches()]).catch(() => {})
      } else if (me.value?.session.branch_id) {
        // Cabang aktif bisa dilepas server (cabang dihapus / hak di cabang dicabut).
        await Promise.all([loadMe(), loadBranches()]).catch(() => {})
      }
      return true
    } catch (err) {
      // Hanya 401 yang berarti sesi berakhir; 429 / gangguan server bersifat sementara.
      if ((err as { status?: number }).status === 401) clear()
      return false
    }
  }

  async function bootstrap() {
    if (import.meta.client) refreshToken.value = localStorage.getItem(REFRESH_KEY)
    if (refreshToken.value && (await tryRefresh())) {
      await loadMe()
      await Promise.all([loadCompanies(), loadBranches()])
    }
    ready.value = true
  }

  async function loadMe() {
    const res = await apiFetch<MeResponse>('/api/v1/auth/me', { token: accessToken.value })
    me.value = res.data
    return res.data
  }

  /** Bahasa pilihan akun setelah disimpan lewat PATCH /users/me (tanpa memuat ulang /auth/me). */
  function setUserLocale(locale: UserResponse['locale']) {
    if (me.value) me.value = { ...me.value, user: { ...me.value.user, locale } }
  }

  async function loadCompanies() {
    const res = await apiFetch<SelectableCompany[]>('/api/v1/auth/companies', {
      token: accessToken.value,
    })
    // Yang terakhir dipilih tampil paling atas.
    companies.value = [...res.data].sort((a, b) => Number(b.is_last) - Number(a.is_last))
    return res.data
  }

  async function loadBranches() {
    if (!accessToken.value) return []
    const res = await apiFetch<SessionBranches>('/api/v1/auth/branches', { token: accessToken.value })
    branches.value = res.data.branches
    return res.data.branches
  }

  // Mengunci sesi ke satu cabang (branchId) atau kembali ke seluruh company (null).
  async function switchBranch(branchId: string | null) {
    const res = await apiFetch<AuthTokenResponse>('/api/v1/auth/switch-branch', {
      method: 'POST',
      body: { branch_id: branchId },
      token: accessToken.value,
    })
    applyTokens(res.data)
    await Promise.all([loadMe(), loadBranches()])
    return res.data
  }

  async function switchCompany(companyId: string) {
    const res = await apiFetch<AuthTokenResponse>('/api/v1/auth/switch-company', {
      method: 'POST',
      body: { company_id: companyId },
      token: accessToken.value,
    })
    applyTokens(res.data)
    await Promise.all([loadMe(), loadCompanies(), loadBranches()])
    return res.data
  }

  async function logout() {
    try {
      await apiFetch('/api/v1/auth/logout', { method: 'POST', token: accessToken.value })
    } catch {
      // abaikan: sesi lokal tetap dibersihkan
    }
    clear()
  }

  return {
    accessToken,
    refreshToken,
    sessionId,
    me,
    companies,
    branches,
    ready,
    isAuthenticated,
    user,
    isPlatformAdmin,
    activeCompanyId,
    activeCompany,
    solution,
    hasCompany,
    activeBranchId,
    activeBranch,
    login,
    tryRefresh,
    bootstrap,
    loadMe,
    setUserLocale,
    loadCompanies,
    switchCompany,
    loadBranches,
    switchBranch,
    logout,
    clear,
  }
})
