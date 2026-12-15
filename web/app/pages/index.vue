<script setup lang="ts">
import type { AdminSummary } from '~/types/api'

// Beranda. Platform admin: ringkasan platform. User lain: aplikasi yang dilanggan company
// aktif; administrasi company dibuka lewat menu akun ("Kelola company").
definePageMeta({ layout: false })

const auth = useAuthStore()
const { brand } = useAppConfig()
useHead({ title: () => (auth.isPlatformAdmin ? 'Dashboard' : 'Beranda') })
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
  <NuxtLayout v-if="auth.isPlatformAdmin" name="default">
    <AppPage head-title="Dashboard" :title="`Halo, ${auth.user?.name ?? ''}`" description="Pantau user, company, dan solution di platform.">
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
          <NuxtLink
            v-for="s in shortcuts"
            :key="s.to"
            :to="s.to"
            class="flex items-start gap-3 rounded-lg border border-default bg-default p-4 transition hover:border-primary/50 hover:shadow-sm"
          >
            <IconTile :icon="s.icon" />
            <span class="min-w-0">
              <span class="block font-semibold text-highlighted">{{ s.title }}</span>
              <span class="block text-sm text-muted">{{ s.description }}</span>
            </span>
          </NuxtLink>
        </div>
      </div>

      <NuxtLink
        v-if="auth.activeCompanyId"
        :to="`/companies/${auth.activeCompanyId}`"
        class="flex items-center gap-3 rounded-lg border border-default bg-default p-4 transition hover:border-primary/50"
      >
        <IconTile icon="i-lucide-building" />
        <span class="min-w-0 flex-1">
          <span class="block font-semibold text-highlighted">{{ auth.activeCompany?.name ?? 'Company aktif' }}</span>
          <span class="block text-sm text-muted">Kelola anggota, cabang, dan role company aktifmu.</span>
        </span>
        <UIcon name="i-lucide-chevron-right" class="size-5 text-dimmed" />
      </NuxtLink>
    </AppPage>
  </NuxtLayout>

  <NuxtLayout v-else name="hub">
    <section class="mx-auto max-w-4xl text-center">
      <BrandLogo size="lg" />
      <h1 class="mt-8 font-display text-4xl font-extrabold tracking-tight sm:text-6xl">
        <span class="text-highlighted">Selamat datang di </span><span class="text-hero">{{ brand.name }}</span>
      </h1>
      <p v-if="brand.tagline" class="mt-4 font-display text-xl font-medium text-default italic sm:text-3xl">
        {{ brand.tagline }}
      </p>
      <p class="mt-4 text-base text-muted sm:text-xl">
        Halo, {{ auth.user?.name }}. Pilih aplikasi di {{ auth.activeCompany?.name ?? 'company aktif' }} untuk mulai bekerja.
      </p>
    </section>

    <div class="mx-auto mt-12 max-w-6xl">
      <div v-if="loading && !subscribed.length" class="grid gap-6 md:grid-cols-2 xl:grid-cols-3">
        <USkeleton v-for="i in 3" :key="i" class="h-32 w-full rounded-lg" />
      </div>

      <div v-else-if="subscribed.length" class="grid gap-6 md:grid-cols-2 xl:grid-cols-3">
        <AppCard v-for="app in subscribed" :key="app.id" :app="app" :href="launchHref(app)" size="lg" />
      </div>

      <UEmpty
        v-else
        class="rounded-lg border border-default bg-default"
        icon="i-lucide-layout-grid"
        title="Belum ada aplikasi"
        :description="perms.can('subscription.manage')
          ? 'Company ini belum berlangganan aplikasi apa pun. Pilih plan di halaman langganan.'
          : 'Company ini belum berlangganan aplikasi apa pun. Hubungi Admin company.'"
        :actions="perms.can('subscription.manage')
          ? [{ label: 'Lihat langganan', icon: 'i-lucide-package', to: `/companies/${auth.activeCompanyId}/subscriptions` }]
          : undefined"
      />
    </div>
  </NuxtLayout>
</template>
