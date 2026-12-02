<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

// Menu akun di kanan atas navbar tiap halaman (AppPage).
const auth = useAuthStore()
const route = useRoute()
const colorMode = useColorMode()
const perms = useCompanyPermissions(() => auth.activeCompanyId)

async function logout() {
  await auth.logout()
  await navigateTo('/login')
}

const role = computed(() => {
  if (auth.isPlatformAdmin) return 'Platform admin'
  return auth.activeCompany?.name ?? identifierOf(auth.user)
})

/** Pintu masuk halaman kelola company (anggota, cabang, role, langganan, pengaturan). */
const companyItems = computed<DropdownMenuItem[]>(() => {
  const cid = auth.activeCompanyId
  if (!cid) return []
  if (route.path.startsWith(`/companies/${cid}`)) {
    return [{ label: 'Kembali ke beranda', icon: 'i-lucide-house', to: '/' }]
  }
  if (!perms.canManage.value) return []
  return [{ label: 'Kelola company', icon: 'i-lucide-building-2', to: `/companies/${cid}` }]
})

const items = computed<DropdownMenuItem[][]>(() => [
  [{ type: 'label', label: auth.user?.name ?? '', description: identifierOf(auth.user), avatar: { text: initials(auth.user?.name) } }],
  ...(companyItems.value.length ? [companyItems.value] : []),
  [
    { label: 'Profil', icon: 'i-lucide-user-round', to: '/profile' },
    { label: 'Undangan', icon: 'i-lucide-mail-open', to: '/invitations' },
  ],
  [
    {
      label: colorMode.value === 'dark' ? 'Mode terang' : 'Mode gelap',
      icon: colorMode.value === 'dark' ? 'i-lucide-sun' : 'i-lucide-moon',
      onSelect: () => { colorMode.preference = colorMode.value === 'dark' ? 'light' : 'dark' },
    },
  ],
  [{ label: 'Keluar', icon: 'i-lucide-log-out', color: 'error', onSelect: logout }],
])
</script>

<template>
  <UDropdownMenu :items="items" :content="{ align: 'end', collisionPadding: 12 }" :ui="{ content: 'w-60' }">
    <button
      type="button"
      class="group flex cursor-pointer items-center gap-2 rounded-xl border border-transparent py-1 pr-2 pl-1 text-left transition hover:border-default hover:bg-elevated/60"
    >
      <span class="relative shrink-0">
        <UAvatar :text="initials(auth.user?.name)" size="md" />
        <span class="absolute right-0 bottom-0 size-2 rounded-full bg-success ring-2 ring-(--ui-bg)" />
      </span>
      <span class="hidden max-w-40 min-w-0 leading-tight sm:block">
        <span class="block truncate text-xs font-semibold text-highlighted">{{ auth.user?.name }}</span>
        <span class="block truncate text-[11px] text-muted">{{ role }}</span>
      </span>
      <UIcon name="i-lucide-chevron-down" class="hidden size-3.5 shrink-0 text-muted transition group-hover:text-highlighted sm:block" />
    </button>
  </UDropdownMenu>
</template>
