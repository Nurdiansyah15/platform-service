<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

defineProps<{ collapsed?: boolean }>()

const { t } = useI18n()
const auth = useAuthStore()
const brand = useBrand()
const route = useRoute()
const toast = useToast()
const { toastError } = useApiError()

const active = computed(() => auth.activeCompany)

async function select(id: string) {
  if (id === auth.activeCompanyId) return
  const previous = auth.activeCompanyId
  try {
    await auth.switchCompany(id)
    toast.add({ title: t('companySwitcher.toast.companySwitched'), color: 'success' })
    // Tetap di halaman yang sama untuk company baru bila sedang di dalam company lama.
    if (previous && route.path.startsWith(`/companies/${previous}`)) {
      await navigateTo(route.path.replace(`/companies/${previous}`, `/companies/${id}`).replace(/\/(members|roles)\/[^/]+$/, '/$1'))
    } else if (!auth.isPlatformAdmin) {
      await navigateTo('/')
    }
  } catch (err) {
    toastError(err, t('companySwitcher.toast.companySwitchFailed'))
  }
}

async function selectBranch(id: string | null) {
  if (id === auth.activeBranchId) return
  try {
    await auth.switchBranch(id)
    toast.add({ title: id ? t('companySwitcher.toast.branchSwitched') : t('companySwitcher.allBranches'), color: 'success' })
  } catch (err) {
    toastError(err, t('companySwitcher.toast.branchSwitchFailed'))
  }
}

// Cabang aktif: hanya bila company aktif punya cabang yang boleh dipilih user.
const branchItems = computed<DropdownMenuItem[]>(() => auth.branches.length === 0
  ? []
  : [
      { type: 'label', label: t('companySwitcher.activeBranch') },
      {
        label: t('companySwitcher.allBranches'),
        icon: auth.activeBranchId ? 'i-lucide-layers' : 'i-lucide-check',
        onSelect: () => selectBranch(null),
      },
      ...auth.branches.map(b => ({
        label: b.name,
        icon: b.id === auth.activeBranchId ? 'i-lucide-check' : 'i-lucide-map-pin',
        onSelect: () => selectBranch(b.id),
      })),
    ])

const subtitle = computed(() => {
  if (!active.value) return auth.isPlatformAdmin ? t('nav.platformAdmin') : t('companySwitcher.selectCompany')
  return auth.activeBranch ? auth.activeBranch.name : (auth.branches.length ? t('companySwitcher.allBranches') : t('companySwitcher.activeCompany'))
})

const items = computed<DropdownMenuItem[][]>(() => [
  auth.companies.map(c => ({
    label: c.name,
    icon: c.id === auth.activeCompanyId ? 'i-lucide-check' : 'i-lucide-building-2',
    onSelect: () => select(c.id),
  })),
  ...(branchItems.value.length ? [branchItems.value] : []),
  [
    { label: t('companySwitcher.createCompany'), icon: 'i-lucide-plus', to: '/onboarding?create=1' },
    ...(auth.isPlatformAdmin ? [{ label: t('companySwitcher.allCompanies'), icon: 'i-lucide-list', to: '/admin/companies' }] : []),
  ],
])
</script>

<template>
  <UDropdownMenu :items="items" :content="{ align: 'start' }" :ui="{ content: 'w-(--reka-dropdown-menu-trigger-width) min-w-64' }">
    <UButton
      v-if="collapsed"
      color="neutral"
      variant="ghost"
      square
      class="data-[state=open]:bg-elevated"
    >
      <IconTile :text="initials(active?.name ?? 'P')" size="sm" />
    </UButton>
    <button
      v-else
      type="button"
      class="group w-full cursor-pointer rounded-lg border border-default bg-elevated/40 px-3 py-2 text-left transition hover:border-primary/40 data-[state=open]:border-primary/40"
    >
      <span class="block text-[11px] font-medium tracking-wide text-dimmed uppercase">{{ t('companySwitcher.label') }}</span>
      <span class="mt-0.5 flex items-center gap-2">
        <IconTile :text="initials(active?.name ?? 'P')" size="sm" class="size-6!" />
        <span class="min-w-0 flex-1">
          <span class="block truncate text-sm font-semibold text-primary">{{ active?.name ?? brand.name }}</span>
          <span class="block truncate text-xs text-muted">{{ subtitle }}</span>
        </span>
        <UIcon name="i-lucide-chevrons-up-down" class="size-4 shrink-0 text-dimmed group-hover:text-highlighted" />
      </span>
    </button>
  </UDropdownMenu>
</template>
