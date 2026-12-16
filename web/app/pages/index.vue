<script setup lang="ts">
import type { AdminSummary } from '~/types/api'

// Beranda. Platform admin: ringkasan platform. User lain: aplikasi yang dilanggan company
// aktif; administrasi company dibuka lewat menu akun ("Kelola company").
definePageMeta({ layout: false })

const auth = useAuthStore()
const brand = useBrand()
const { t } = useI18n()
useHead({ title: () => (auth.isPlatformAdmin ? t('nav.dashboard') : t('nav.home')) })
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
    error.value = (err as { message?: string }).message || t('page.home.loadFailed')
  }
})

const shortcuts = computed(() => [
  { title: t('page.home.shortcuts.createUser'), description: t('page.home.shortcuts.createUserDescription'), icon: 'i-lucide-user-plus', to: '/admin/users?create=1' },
  { title: t('page.home.shortcuts.manageCompany'), description: t('page.home.shortcuts.manageCompanyDescription'), icon: 'i-lucide-building-2', to: '/admin/companies' },
  { title: t('page.home.shortcuts.manageSolution'), description: t('page.home.shortcuts.manageSolutionDescription'), icon: 'i-lucide-boxes', to: '/admin/solutions' },
])
</script>

<template>
  <NuxtLayout v-if="auth.isPlatformAdmin" name="default">
    <AppPage :head-title="t('nav.dashboard')" :title="t('page.home.greeting', { name: auth.user?.name ?? '' })" :description="t('page.home.description')">
      <UAlert v-if="error" color="error" variant="subtle" :title="error" />

      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard :label="t('page.home.stats.activeUsers')" icon="i-lucide-users" :value="summary?.users.active" to="/admin/users"
          :hint="summary ? t('page.home.stats.usersHint', { suspended: summary.users.suspended, admins: summary.users.admins }) : undefined" />
        <StatCard :label="t('page.home.stats.activeCompanies')" icon="i-lucide-building-2" :value="summary?.companies.active" to="/admin/companies"
          :hint="summary ? t('page.home.stats.companiesHint', { suspended: summary.companies.suspended, closed: summary.companies.closed }) : undefined" />
        <StatCard :label="t('page.home.stats.activeSolutions')" icon="i-lucide-boxes" :value="summary?.solutions.active" to="/admin/solutions"
          :hint="summary ? t('page.home.stats.solutionsHint', { inactive: summary.solutions.inactive }) : undefined" />
        <StatCard :label="t('page.home.stats.activeClients')" icon="i-lucide-plug" :value="summary?.active_clients" :hint="t('page.home.stats.clientsHint')" />
      </div>

      <AppLauncher />

      <div>
        <h2 class="mb-3 text-sm font-semibold text-highlighted">{{ t('page.home.shortcuts.title') }}</h2>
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
          <span class="block font-semibold text-highlighted">{{ auth.activeCompany?.name ?? t('page.home.activeCompany') }}</span>
          <span class="block text-sm text-muted">{{ t('page.home.activeCompanyDescription') }}</span>
        </span>
        <UIcon name="i-lucide-chevron-right" class="size-5 text-dimmed" />
      </NuxtLink>
    </AppPage>
  </NuxtLayout>

  <NuxtLayout v-else name="hub">
    <section class="mx-auto max-w-4xl text-center">
      <BrandLogo size="lg" />
      <h1 class="mt-6 font-display text-2xl font-bold tracking-tight sm:text-3xl lg:whitespace-nowrap lg:text-4xl">
        <i18n-t keypath="page.home.welcome" tag="span" class="text-highlighted" scope="global">
          <template #brand><span class="text-hero">{{ brand.name }}</span></template>
        </i18n-t>
      </h1>
      <p v-if="brand.tagline" class="mt-2 font-display text-base font-medium text-default italic sm:text-lg">
        {{ brand.tagline }}
      </p>
      <p class="mt-3 text-sm text-muted sm:text-base">
        {{ t('page.home.hubIntro', { name: auth.user?.name ?? '', company: auth.activeCompany?.name ?? t('page.home.activeCompanyFallback') }) }}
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
        :title="t('page.home.empty.title')"
        :description="perms.can('subscription.manage')
          ? t('page.home.empty.manage')
          : t('page.home.empty.member')"
        :actions="perms.can('subscription.manage')
          ? [{ label: t('page.home.empty.viewSubscriptions'), icon: 'i-lucide-package', to: `/companies/${auth.activeCompanyId}/subscriptions` }]
          : undefined"
      />
    </div>
  </NuxtLayout>
</template>
