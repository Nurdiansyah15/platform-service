<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ImportListItem, ImportResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

// Riwayat impor company dari solution standalone (docs/domain/solution-import.md). Impor dijalankan backend
// solution; console memantau, menutup (complete), dan membatalkan (revert) impor.
const ctx = useSolutionContext()
const { t } = useI18n()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const status = ref<string | undefined>()
const list = useListQuery<ImportListItem>(
  () => `/api/v1/solutions/${ctx.solutionId.value}/imports`,
  { filters: { status }, syncUrl: true },
)

const detailOf = ref<ImportListItem | null>(null)

function importPath(i: ImportListItem, action: string) {
  return `/api/v1/solutions/${ctx.solutionId.value}/imports/${i.import_id}/${action}`
}

async function complete(i: ImportListItem) {
  const ok = await confirm({
    title: t('page.adminSolutionImports.confirm.complete.title'),
    description: t('page.adminSolutionImports.confirm.complete.description'),
    confirmLabel: t('page.adminSolutionImports.actions.complete'),
  })
  if (!ok) return
  try {
    await api.post(importPath(i, 'complete'))
    toast.add({ title: t('page.adminSolutionImports.toast.completed'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

async function revert(i: ImportListItem) {
  const ok = await confirm({
    title: t('page.adminSolutionImports.confirm.revert.title'),
    description: i.mode === 'create'
      ? t('page.adminSolutionImports.confirm.revert.descriptionCreate')
      : t('page.adminSolutionImports.confirm.revert.descriptionMerge'),
    confirmLabel: t('page.adminSolutionImports.actions.revert'),
    danger: true,
    typeToConfirm: i.company_ref,
  })
  if (!ok) return
  try {
    const res = await api.post<ImportResponse>(importPath(i, 'revert'))
    const counts = res.data.revert_counts ?? {}
    toast.add({
      title: t('page.adminSolutionImports.toast.reverted'),
      description: Object.entries(counts).map(([k, v]) => `${trOr(`page.adminSolutionImports.revertCounts.${k}`, k)}: ${v}`).join(' · ') || undefined,
      color: 'success',
    })
    list.reload()
  } catch (err) {
    toastError(err, t('page.adminSolutionImports.toast.revertFailed'))
  }
}

function rowActions(i: ImportListItem): DropdownMenuItem[][] {
  const groups: DropdownMenuItem[][] = [
    [
      { label: t('page.adminSolutionImports.actions.detail'), icon: 'i-lucide-file-search', onSelect: () => { detailOf.value = i } },
      { label: t('page.adminSolutionImports.actions.openCompany'), icon: 'i-lucide-building-2', to: `/companies/${i.company_id}` },
    ],
  ]
  if (i.status === 'applied') {
    groups.push([
      { label: t('page.adminSolutionImports.actions.complete'), icon: 'i-lucide-circle-check', onSelect: () => complete(i) },
      { label: t('page.adminSolutionImports.actions.revert'), icon: 'i-lucide-undo-2', color: 'error', onSelect: () => revert(i) },
    ])
  }
  return groups
}

const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns = computed<TableColumn<ImportListItem>[]>(() => [
  {
    id: 'source',
    header: t('page.adminSolutionImports.columns.source'),
    cell: ({ row }) => h('div', { class: 'min-w-0' }, [
      h('p', { class: 'font-medium text-highlighted' }, t('page.adminSolutionImports.sourceLine', { instance: row.original.source_instance, ref: row.original.company_ref })),
      h('p', { class: 'text-xs text-muted' }, row.original.source_system),
    ]),
  },
  {
    accessorKey: 'mode',
    header: t('page.adminSolutionImports.columns.mode'),
    cell: ({ row }) => h(UBadge, { size: 'sm', color: 'neutral', variant: 'outline' }, () => row.original.mode === 'merge' ? t('page.adminSolutionImports.modes.merge') : t('page.adminSolutionImports.modes.create')),
  },
  { accessorKey: 'run', header: 'Run', cell: ({ row }) => h('span', { class: 'tabular-nums' }, String(row.original.run)) },
  { accessorKey: 'exported_at', header: t('page.adminSolutionImports.columns.exportedAt'), cell: ({ row }) => formatDateTime(row.original.exported_at) },
  { accessorKey: 'updated_at', header: t('common.updatedAt'), cell: ({ row }) => formatRelative(row.original.updated_at) },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') }))),
  },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionImports.title')" :trail="[{ label: t('page.adminSolutionImports.title') }]">
    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      :description="t('page.adminSolutionImports.info')"
    />

    <USelect v-model="status" :items="statusOptions(['applied', 'completed', 'reverted'])" :placeholder="t('status.all')" class="w-40" />
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-import" :title="t('page.adminSolutionImports.empty')" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <ImportDetail v-model:item="detailOf" :solution-id="ctx.solutionId.value" />
  </SolutionPage>
</template>
