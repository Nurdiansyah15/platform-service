<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { BenefitResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const status = ref<string | undefined>()
const source = ref<string | undefined>()
const list = useListQuery<BenefitResponse>(
  () => `/api/v1/solutions/${ctx.solutionId.value}/benefits`,
  { filters: { status, source }, syncUrl: true },
)

const showForm = ref(false)
const editing = ref<BenefitResponse | null>(null)
function openForm(b: BenefitResponse | null) {
  editing.value = b
  showForm.value = true
}

async function setStatus(b: BenefitResponse, next: BenefitResponse['status']) {
  if (next === 'deprecated') {
    const ok = await confirm({
      title: `Tandai ${b.name} usang?`,
      description: 'Benefit tidak dapat dipasang baru. Langganan yang sudah memilikinya tetap mendapatkannya.',
      confirmLabel: 'Tandai usang',
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/benefits/${b.id}`, { status: next })
    toast.add({ title: 'Benefit diperbarui', color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const TYPES: Record<string, string> = { boolean: 'Ya / tidak', integer: 'Bilangan bulat', decimal: 'Desimal', string: 'Teks', json: 'JSON' }

const columns: TableColumn<BenefitResponse>[] = [
  {
    accessorKey: 'name',
    header: 'Benefit',
    cell: ({ row }) => h('div', [
      h('p', { class: 'font-medium text-highlighted' }, row.original.name),
      h('p', { class: 'font-mono text-xs text-muted' }, row.original.code),
    ]),
  },
  { accessorKey: 'group_name', header: 'Grup', cell: ({ row }) => row.original.group_name ?? '—' },
  { accessorKey: 'value_type', header: 'Jenis nilai', cell: ({ row }) => TYPES[row.original.value_type] + (row.original.unit ? ` (${row.original.unit})` : '') },
  { accessorKey: 'source', header: 'Sumber', cell: ({ row }) => row.original.source === 'sync' ? 'Katalog solution' : 'Manual' },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    cell: ({ row }) => {
      const b = row.original
      if (b.source === 'sync') return null
      return h('div', { class: 'text-right' }, h(UDropdownMenu, {
        items: [[
          { label: 'Ubah', icon: 'i-lucide-pencil', onSelect: () => openForm(b) },
          b.status === 'active'
            ? { label: 'Tandai usang', icon: 'i-lucide-archive', onSelect: () => setStatus(b, 'deprecated') }
            : { label: 'Aktifkan', icon: 'i-lucide-play', onSelect: () => setStatus(b, 'active') },
        ]],
        content: { align: 'end' },
      }, () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': 'Aksi' })))
    },
  },
]
</script>

<template>
  <SolutionPage title="Benefit" :trail="[{ label: 'Benefit' }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">Buat benefit</UButton>
    </template>

    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      description="Benefit dari katalog solution dikelola kode solution dan hanya dapat dilihat di sini. Nilainya per plan diatur di tab Plan."
    />
    <div class="flex flex-wrap gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" placeholder="Cari benefit" class="w-64" />
      <USelect v-model="status" :items="statusOptions(['active', 'deprecated'])" placeholder="Semua status" class="w-40" />
      <USelect
        v-model="source"
        :items="[{ label: 'Semua sumber', value: undefined }, { label: 'Katalog solution', value: 'sync' }, { label: 'Manual', value: 'manual' }]"
        placeholder="Semua sumber"
        class="w-44"
      />
    </div>
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />
    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-list-checks" title="Belum ada benefit" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <BenefitFormModal v-model:open="showForm" :solution-id="ctx.solutionId.value" :benefit="editing" @saved="list.reload" />
  </SolutionPage>
</template>
