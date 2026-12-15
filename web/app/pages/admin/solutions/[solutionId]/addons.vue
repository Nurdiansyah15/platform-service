<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { AddonResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const { t } = useI18n()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const addons = ref<AddonResponse[]>([])
const loading = ref(false)
const error = ref('')
async function load() {
  loading.value = true
  error.value = ''
  try {
    addons.value = await fetchAll<AddonResponse>(`/api/v1/solutions/${ctx.solutionId.value}/addons`)
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.adminSolutionAddons.loadFailed')
  } finally {
    loading.value = false
  }
}
watch(ctx.solutionId, load, { immediate: true })

const showForm = ref(false)
const editing = ref<AddonResponse | null>(null)
function openForm(a: AddonResponse | null) {
  editing.value = a
  showForm.value = true
}

async function archive(a: AddonResponse) {
  const ok = await confirm({
    title: t('page.adminSolutionAddons.confirm.archive.title', { name: a.name }),
    description: t('page.adminSolutionAddons.confirm.archive.description'),
    confirmLabel: t('page.adminSolutionAddons.actions.archive'),
    danger: true,
    typeToConfirm: a.code,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/addons/${a.id}`)
    toast.add({ title: t('page.adminSolutionAddons.toast.archived'), color: 'success' })
    load()
  } catch (err) {
    toastError(err)
  }
}

const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns = computed<TableColumn<AddonResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: 'Add-on',
    cell: ({ row }) => h('div', [
      h('p', { class: 'font-medium text-highlighted' }, row.original.name),
      h('p', { class: 'font-mono text-xs text-muted' }, row.original.code),
    ]),
  },
  {
    id: 'price',
    header: t('page.adminSolutionAddons.columns.price'),
    cell: ({ row }) => t('page.adminSolutionAddons.price', {
      price: formatPrice(row.original.price, row.original.currency),
      cycle: cycleLabel(row.original.billing_cycle === 'yearly' ? 12 : 1),
    }),
  },
  { accessorKey: 'is_active', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.is_active ? 'active' : 'inactive' }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, {
      items: [
        [{ label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openForm(row.original) }],
        [{ label: t('page.adminSolutionAddons.actions.archive'), icon: 'i-lucide-archive', color: 'error', onSelect: () => archive(row.original) }],
      ],
      content: { align: 'end' },
    }, () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') }))),
  },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionAddons.title')" :trail="[{ label: t('page.adminSolutionAddons.title') }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">{{ t('page.adminSolutionAddons.create') }}</UButton>
    </template>

    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <UTable :data="addons" :columns="columns" :loading="loading" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-package-plus" :title="t('page.adminSolutionAddons.empty')" variant="naked" />
      </template>
    </UTable>

    <SectionCard v-if="addons.length" :title="t('page.adminSolutionAddons.benefits.title')" :description="t('page.adminSolutionAddons.benefits.description')">
      <BenefitMatrix kind="addons" :solution-id="ctx.solutionId.value" :items="addons" />
    </SectionCard>

    <AddonFormModal v-model:open="showForm" :solution-id="ctx.solutionId.value" :addon="editing" @saved="load" />
  </SolutionPage>
</template>
