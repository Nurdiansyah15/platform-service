<script setup lang="ts">
import type { BreadcrumbItem } from '@nuxt/ui'

// Kerangka halaman kelola company: breadcrumb, navigasi section (member: di sidebar; platform
// admin: tab di atas halaman seperti SolutionPage), dan penjaga akses (member wajib
// mengaktifkan company dulu).
const props = defineProps<{
  title: string
  /** Breadcrumb tambahan setelah nama company & section. */
  trail?: BreadcrumbItem[]
  section?: { label: string; to: string }
  narrow?: boolean
}>()

const ctx = useCompanyContext()
const auth = useAuthStore()
const perms = useCompanyPermissions()
const toast = useToast()
const { toastError } = useApiError()
const switching = ref(false)

const base = computed(() => `/companies/${ctx.companyId.value}`)
const navItems = useCompanyNav(() => auth.isPlatformAdmin ? ctx.companyId.value : null)

const breadcrumbs = computed<BreadcrumbItem[]>(() => {
  const items: BreadcrumbItem[] = [
    ...(auth.isPlatformAdmin ? [{ label: 'Companies', icon: 'i-lucide-building-2', to: '/admin/companies' }] : []),
    { label: ctx.company.value?.name ?? 'Company', icon: auth.isPlatformAdmin ? undefined : 'i-lucide-building-2', to: base.value },
  ]
  if (props.section) items.push({ label: props.section.label, to: props.section.to })
  return [...items, ...(props.trail ?? [])]
})

async function activate() {
  switching.value = true
  try {
    await auth.switchCompany(ctx.companyId.value)
    toast.add({ title: 'Company diaktifkan', color: 'success' })
    await ctx.load()
  } catch (err) {
    toastError(err, 'Gagal mengaktifkan company')
  } finally {
    switching.value = false
  }
}

watch(ctx.companyId, () => ctx.load(), { immediate: true })
watch(ctx.canAccess, v => v && ctx.load())
</script>

<template>
  <AppPage :title="title" :breadcrumbs="ctx.canAccess.value ? breadcrumbs : undefined" :narrow="narrow">
    <template #actions>
      <template v-if="ctx.canAccess.value">
        <UTooltip
          v-if="perms.readOnly.value"
          text="Kamu tidak punya izin mengelola company ini. Minta Admin company memberimu role."
        >
          <UBadge color="neutral" variant="subtle" icon="i-lucide-eye" class="shrink-0">Hanya lihat</UBadge>
        </UTooltip>
        <slot name="actions" />
      </template>
    </template>

    <template v-if="navItems.length" #toolbar>
      <UNavigationMenu :items="navItems" highlight class="-mx-1 flex-1" />
    </template>

    <template v-if="$slots['title-trailing']" #title-trailing>
      <slot name="title-trailing" />
    </template>
    <template v-if="$slots.description" #description>
      <slot name="description" />
    </template>
    <UEmpty
      v-if="!ctx.canAccess.value"
      icon="i-lucide-building-2"
      :title="ctx.isMemberOf.value ? 'Company ini belum aktif' : 'Tidak ada akses'"
      :description="ctx.isMemberOf.value
        ? 'Aktifkan company ini untuk mengelola anggota, cabang, dan role-nya.'
        : 'Kamu bukan anggota aktif company ini.'"
      :actions="ctx.isMemberOf.value
        ? [{ label: 'Aktifkan company ini', icon: 'i-lucide-check', loading: switching, onClick: activate }]
        : [{ label: 'Kembali ke beranda', color: 'neutral', variant: 'outline', to: '/' }]"
    />
    <UAlert v-else-if="ctx.error.value" color="error" variant="subtle" :title="ctx.error.value" />
    <slot v-else />
  </AppPage>
</template>
