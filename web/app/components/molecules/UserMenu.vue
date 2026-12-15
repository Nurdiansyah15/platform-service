<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

// Menu akun (avatar, nama, keterangan) di pojok kanan atas header (AppPage & layout hub).

const { t } = useI18n()
const auth = useAuthStore()
const route = useRoute()
const appLocale = useAppLocale()
const perms = useCompanyPermissions(() => auth.activeCompanyId)

async function logout() {
  await auth.logout()
  await navigateTo('/login')
}

const role = computed(() => {
  if (auth.isPlatformAdmin) return t('userMenu.platformAdmin')
  return auth.activeCompany?.name ?? identifierOf(auth.user)
})

/** Pintu masuk halaman kelola company (anggota, cabang, role, langganan, pengaturan). */
const companyItems = computed<DropdownMenuItem[]>(() => {
  const cid = auth.activeCompanyId
  if (!cid) return []
  if (route.path.startsWith(`/companies/${cid}`)) {
    return [{ label: t('userMenu.backHome'), icon: 'i-lucide-house', to: '/' }]
  }
  if (!perms.canManage.value) return []
  return [{ label: t('userMenu.manageCompany'), icon: 'i-lucide-building-2', to: `/companies/${cid}` }]
})

const items = computed<DropdownMenuItem[][]>(() => [
  [{ type: 'label', label: auth.user?.name ?? '', description: identifierOf(auth.user), avatar: { text: initials(auth.user?.name) } }],
  ...(companyItems.value.length ? [companyItems.value] : []),
  [
    { label: t('userMenu.profile'), icon: 'i-lucide-user-round', to: '/profile' },
    { label: t('userMenu.invitations'), icon: 'i-lucide-mail-open', to: '/invitations' },
    {
      label: t('locale.label'),
      icon: 'i-lucide-languages',
      children: appLocale.options.map(o => ({
        label: o.label,
        type: 'checkbox' as const,
        checked: o.code === appLocale.locale.value,
        onSelect: () => appLocale.setLocale(o.code),
      })),
    },
  ],
  [{ label: t('userMenu.logout'), icon: 'i-lucide-log-out', color: 'error', onSelect: logout }],
])
</script>

<template>
  <UDropdownMenu
    :items="items"
    :content="{ align: 'end', collisionPadding: 12 }"
    :ui="{ content: 'w-60' }"
  >
    <button
      type="button"
      class="group flex min-w-0 cursor-pointer items-center gap-2.5 rounded-lg border border-transparent p-1.5 pr-2 text-left transition hover:border-default hover:bg-elevated/60 data-[state=open]:bg-elevated/60"
    >
      <span class="relative shrink-0">
        <UAvatar :text="initials(auth.user?.name)" size="md" class="rounded-lg bg-tile text-tile-foreground" />
        <span class="absolute -right-0.5 -bottom-0.5 size-2.5 rounded-full bg-success ring-2 ring-(--ui-bg)" />
      </span>
      <span class="hidden max-w-48 min-w-0 flex-1 leading-tight sm:block">
        <span class="block truncate text-sm font-semibold text-highlighted">{{ auth.user?.name }}</span>
        <span class="block truncate text-xs text-muted">{{ role }}</span>
      </span>
      <UIcon
        name="i-lucide-chevrons-up-down"
        class="hidden size-4 shrink-0 text-muted transition group-hover:text-highlighted sm:block"
      />
    </button>
  </UDropdownMenu>
</template>
