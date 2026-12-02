<script setup lang="ts">
import type { AdminSummary } from '~/types/api'

// Beranda. Platform admin: ringkasan platform. User lain: aplikasi yang dilanggan company
// aktif; administrasi company dibuka lewat menu akun ("Kelola company").
const auth = useAuthStore()
const api = useApi()
const summary = ref<AdminSummary | null>(null)
const error = ref('')

const { apps, loading, launchHref } = useApps()
const perms = useCompanyPermissions(() => auth.activeCompanyId)
/** Solution yang bisa dibuka company aktif (console sendiri dan yang belum dilanggan tidak). */
const subscribed = computed(() => apps.value.filter(a => !a.is_current && !a.subscription_required))

onMounted(async () => {
  if (!auth.isPlatformAdmin) return
  try {
    summary.value = (await api.get<AdminSummary>('/api/v1/admin/summary')).data
  } catch (err) {
    error.value = (err as { message?: string }).message || 'Gagal memuat ringkasan'
  }
})

const shortcuts = [
  { title: 'Buat user', description: 'Akun baru untuk karyawan pelanggan.', icon: 'i-lucide-user-plus', to: '/admin/users?create=1' },
  { title: 'Kelola company', description: 'Lihat dan buka company mana pun.', icon: 'i-lucide-building-2', to: '/admin/companies' },
  { title: 'Kelola solution', description: 'Role global, permission, dan client.', icon: 'i-lucide-boxes', to: '/admin/solutions' },
]
</script>

<template>
  <AppPage v-if="auth.isPlatformAdmin" :title="`Halo, ${auth.user?.name ?? ''}`" description="Ringkasan platform.">
    <UAlert v-if="error" color="error" variant="subtle" :title="error" />

    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard label="User aktif" icon="i-lucide-users" :value="summary?.users.active" to="/admin/users"
        :hint="summary ? `${summary.users.suspended} ditangguhkan · ${summary.users.admins} admin` : undefined" />
      <StatCard label="Company aktif" icon="i-lucide-building-2" :value="summary?.companies.active" to="/admin/companies"
        :hint="summary ? `${summary.companies.suspended} ditangguhkan · ${summary.companies.closed} ditutup` : undefined" />
      <StatCard label="Solution aktif" icon="i-lucide-boxes" :value="summary?.solutions.active" to="/admin/solutions"
        :hint="summary ? `${summary.solutions.inactive} nonaktif` : undefined" />
      <StatCard label="Client aktif" icon="i-lucide-plug" :value="summary?.active_clients" hint="Kredensial service backend" />
    </div>

    <AppLauncher />

    <div>
      <h2 class="mb-3 text-sm font-semibold text-highlighted">Pintasan</h2>
      <div class="grid gap-4 sm:grid-cols-3">
        <UPageCard v-for="s in shortcuts" :key="s.to" v-bind="s" variant="outline" spotlight />
      </div>
    </div>

    <UPageCard
      v-if="auth.activeCompanyId"
      :title="auth.activeCompany?.name ?? 'Company aktif'"
      description="Kelola anggota, cabang, dan role company aktifmu."
      icon="i-lucide-building"
      :to="`/companies/${auth.activeCompanyId}`"
      variant="subtle"
    />
  </AppPage>

  <AppPage v-else title="Beranda">
    <div class="space-y-1">
      <h1 class="text-xl font-semibold text-highlighted">Halo, {{ auth.user?.name }}</h1>
      <p class="text-sm text-muted">Aplikasi yang dapat kamu buka di {{ auth.activeCompany?.name ?? 'company aktif' }}.</p>
    </div>

    <div v-if="loading && !subscribed.length" class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <USkeleton v-for="i in 3" :key="i" class="h-28 w-full" />
    </div>

    <div v-else-if="subscribed.length" class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <a
        v-for="app in subscribed"
        :key="app.id"
        :href="launchHref(app)"
        class="group flex items-start gap-4 rounded-xl border border-default p-5 transition hover:border-primary hover:bg-primary/5"
      >
        <AppIcon :app="app" size="xl" />
        <span class="min-w-0 flex-1 space-y-1">
          <span class="block truncate font-semibold text-highlighted">{{ app.name }}</span>
          <span class="line-clamp-2 text-sm text-muted">{{ app.description ?? app.code }}</span>
        </span>
        <UIcon name="i-lucide-arrow-up-right" class="size-4 shrink-0 text-dimmed transition group-hover:text-primary" />
      </a>
    </div>

    <UEmpty
      v-else
      icon="i-lucide-layout-grid"
      title="Belum ada aplikasi"
      :description="perms.can('subscription.manage')
        ? 'Company ini belum berlangganan aplikasi apa pun. Pilih plan di halaman langganan.'
        : 'Company ini belum berlangganan aplikasi apa pun. Hubungi Admin company.'"
      :actions="perms.can('subscription.manage')
        ? [{ label: 'Lihat langganan', icon: 'i-lucide-package', to: `/companies/${auth.activeCompanyId}/subscriptions` }]
        : undefined"
    />
  </AppPage>
</template>
