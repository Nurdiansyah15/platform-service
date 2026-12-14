<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ImportListItem, ImportResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

// Riwayat impor company dari solution standalone (docs/domain/solution-import.md). Impor dijalankan backend
// solution; console memantau, menutup (complete), dan membatalkan (revert) impor.
const ctx = useSolutionContext()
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
    title: 'Tandai impor selesai?',
    description: 'Platform menjadi sumber kebenaran untuk company ini. Bundle berbeda dari solution ditolak dan impor tidak dapat di-revert lagi. Biasanya dilakukan backend solution setelah pindah.',
    confirmLabel: 'Tandai selesai',
  })
  if (!ok) return
  try {
    await api.post(importPath(i, 'complete'))
    toast.add({ title: 'Impor ditandai selesai', color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

async function revert(i: ImportListItem) {
  const ok = await confirm({
    title: 'Revert impor?',
    description: i.mode === 'create'
      ? 'Company hasil impor ditutup, semua member dikeluarkan, langganan dibatalkan, dan akun yang dibuat impor dinonaktifkan. Ditolak bila company sudah diubah di luar impor.'
      : 'Yang ditambahkan impor ke company ini dicabut: penugasan, keanggotaan baru, cabang dan role yang dibuat, serta langganan dari impor. Ditolak bila company sudah diubah di luar impor.',
    confirmLabel: 'Revert',
    danger: true,
    typeToConfirm: i.company_ref,
  })
  if (!ok) return
  try {
    const res = await api.post<ImportResponse>(importPath(i, 'revert'))
    const counts = res.data.revert_counts ?? {}
    toast.add({
      title: 'Impor di-revert',
      description: Object.entries(counts).map(([k, v]) => `${REVERT_LABEL[k] ?? k}: ${v}`).join(' · ') || undefined,
      color: 'success',
    })
    list.reload()
  } catch (err) {
    toastError(err, 'Gagal me-revert impor')
  }
}

const REVERT_LABEL: Record<string, string> = {
  company_closed: 'company ditutup',
  members_removed: 'member dikeluarkan',
  assignments_removed: 'penugasan dicabut',
  roles_deleted: 'role dihapus',
  branches_deleted: 'cabang dihapus',
  subscription_canceled: 'langganan dibatalkan',
  users_deactivated: 'akun dinonaktifkan',
}

function rowActions(i: ImportListItem): DropdownMenuItem[][] {
  const groups: DropdownMenuItem[][] = [
    [
      { label: 'Detail & refs', icon: 'i-lucide-file-search', onSelect: () => { detailOf.value = i } },
      { label: 'Buka company', icon: 'i-lucide-building-2', to: `/companies/${i.company_id}` },
    ],
  ]
  if (i.status === 'applied') {
    groups.push([
      { label: 'Tandai selesai', icon: 'i-lucide-circle-check', onSelect: () => complete(i) },
      { label: 'Revert', icon: 'i-lucide-undo-2', color: 'error', onSelect: () => revert(i) },
    ])
  }
  return groups
}

const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns: TableColumn<ImportListItem>[] = [
  {
    id: 'source',
    header: 'Sumber',
    cell: ({ row }) => h('div', { class: 'min-w-0' }, [
      h('p', { class: 'font-medium text-highlighted' }, `${row.original.source_instance} · company ${row.original.company_ref}`),
      h('p', { class: 'text-xs text-muted' }, row.original.source_system),
    ]),
  },
  {
    accessorKey: 'mode',
    header: 'Mode',
    cell: ({ row }) => h(UBadge, { size: 'sm', color: 'neutral', variant: 'outline' }, () => row.original.mode === 'merge' ? 'Gabung' : 'Baru'),
  },
  { accessorKey: 'run', header: 'Run', cell: ({ row }) => h('span', { class: 'tabular-nums' }, String(row.original.run)) },
  { accessorKey: 'exported_at', header: 'Diekspor', cell: ({ row }) => formatDateTime(row.original.exported_at) },
  { accessorKey: 'updated_at', header: 'Diperbarui', cell: ({ row }) => formatRelative(row.original.updated_at) },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': 'Aksi' }))),
  },
]
</script>

<template>
  <SolutionPage title="Impor" :trail="[{ label: 'Impor' }]">
    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      description="Impor dijalankan backend solution dengan client ber-scope org:import (lihat panduan Impor company). Revert hanya tersedia sebelum impor selesai dan selama company belum diubah di luar impor."
    />

    <USelect v-model="status" :items="statusOptions(['applied', 'completed', 'reverted'])" placeholder="Semua status" class="w-40" />
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-import" title="Belum ada impor" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <ImportDetail v-model:item="detailOf" :solution-id="ctx.solutionId.value" />
  </SolutionPage>
</template>
