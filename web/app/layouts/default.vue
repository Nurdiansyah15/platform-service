<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

// Shell: sidebar (logo, switcher company, menu bergrup berlabel, dokumentasi) + panel
// halaman (AppPage; menu akun di navbar kanan atas). Sidebar yang diciutkan di desktop disembunyikan penuh;
// tombol di navbar memunculkannya lagi.
const { t } = useI18n()
const auth = useAuthStore()
const route = useRoute()
const open = ref(false)
const collapsed = ref(false)

const close = () => { open.value = false }

/** Sedang berada di halaman kelola company (`/companies/[id]/**`). */
const companyId = computed(() => {
  const m = route.path.match(/^\/companies\/([^/]+)/)
  return m ? m[1] : null
})
// Member: menu kelola company di sidebar. Platform admin: tab di atas halaman (CompanyPage).
const companyNav = useCompanyNav(() => auth.isPlatformAdmin ? null : companyId.value)

const topLinks = computed<NavigationMenuItem[][]>(() => {
  const groups: NavigationMenuItem[][] = [[
    { label: t('nav.mainMenu'), type: 'label' },
    { label: auth.isPlatformAdmin ? t('nav.dashboard') : t('nav.home'), icon: 'i-lucide-layout-dashboard', to: '/', exact: true, onSelect: close },
  ]]
  if (companyNav.value.length) {
    groups.push([
      { label: t('nav.manageCompany'), type: 'label' },
      ...companyNav.value.map(item => ({ ...item, onSelect: close })),
    ])
  }
  if (auth.isPlatformAdmin) {
    groups.push([
      { label: t('nav.platformAdmin'), type: 'label' },
      // Detail company (/companies/**) bagian dari menu Companies bagi admin.
      { label: t('nav.companies'), icon: 'i-lucide-building-2', to: '/admin/companies', active: route.path.startsWith('/admin/companies') || !!companyId.value, onSelect: close },
      { label: t('nav.solutions'), icon: 'i-lucide-boxes', to: '/admin/solutions', onSelect: close },
      { label: t('nav.subscriptions'), icon: 'i-lucide-package', to: '/admin/subscriptions', onSelect: close },
      { label: t('nav.planRequests'), icon: 'i-lucide-inbox', to: '/admin/plan-requests', onSelect: close },
      { label: t('nav.users'), icon: 'i-lucide-user-cog', to: '/admin/users', onSelect: close },
      { label: t('nav.audit'), icon: 'i-lucide-scroll-text', to: '/admin/audit', onSelect: close },
    ])
  }
  return groups
})

const docs = useDocsAccess()
const bottomLinks = computed<NavigationMenuItem[]>(() => docs.allowed.value
  ? [{ label: t('nav.docs'), icon: 'i-lucide-book-open', to: '/docs', onSelect: close }]
  : [])
</script>

<template>
  <UDashboardGroup>
    <UDashboardSidebar
      id="main"
      v-model:open="open"
      v-model:collapsed="collapsed"
      collapsible
      resizable
      toggle-side="right"
      class="bg-sidebar"
      :class="collapsed && 'lg:hidden'"
      :ui="{
        header: 'h-auto justify-center py-4 border-b border-default',
        body: 'p-3 sm:px-3 space-y-3',
      }"
    >
      <template #header>
        <BrandLogo to="/" size="sm" />
      </template>

      <template #default>
        <CompanySwitcher />

        <UNavigationMenu
          v-for="(group, i) in topLinks"
          :key="i"
          :items="group"
          orientation="vertical"
        />

        <div v-if="bottomLinks.length" class="mt-auto border-t border-default pt-3">
          <UNavigationMenu :items="bottomLinks" orientation="vertical" />
        </div>
      </template>
    </UDashboardSidebar>

    <slot />
  </UDashboardGroup>
</template>
