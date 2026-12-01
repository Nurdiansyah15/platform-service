<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { AddonResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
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
    error.value = (err as { message?: string }).message || 'Gagal memuat add-on'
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
    title: `Arsipkan ${a.name}?`,
    description: 'Add-on tidak dapat dipasang lagi dan tidak dapat dikembalikan.',
    confirmLabel: 'Arsipkan',
    danger: true,
    typeToConfirm: a.code,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/addons/${a.id}`)
    toast.add({ title: 'Add-on diarsipkan', color: 'success' })
    load()
  } catch (err) {
    toastError(err)
  }
}

const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns: TableColumn<AddonResponse>[] = [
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
    header: 'Harga',
    cell: ({ row }) => `${formatPrice(row.original.price, row.original.currency)} ${cycleLabel(row.original.billing_cycle === 'yearly' ? 12 : 1)}`,
  },
  { accessorKey: 'is_active', header: 'Status', cell: ({ row }) => h(StatusBadge, { status: row.original.is_active ? 'active' : 'inactive' }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, {
      items: [
        [{ label: 'Ubah', icon: 'i-lucide-pencil', onSelect: () => openForm(row.original) }],
        [{ label: 'Arsipkan', icon: 'i-lucide-archive', color: 'error', onSelect: () => archive(row.original) }],
      ],
      content: { align: 'end' },
    }, () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': 'Aksi' }))),
  },
]
</script>

<template>
  <SolutionPage title="Add-on" :trail="[{ label: 'Add-on' }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">Buat add-on</UButton>
    </template>

    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <UTable :data="addons" :columns="columns" :loading="loading" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-package-plus" title="Belum ada add-on" variant="naked" />
      </template>
    </UTable>

    <SectionCard v-if="addons.length" title="Benefit per add-on" description="Perubahan berlaku untuk pemasangan berikutnya.">
      <BenefitMatrix kind="addons" :solution-id="ctx.solutionId.value" :items="addons" />
    </SectionCard>

    <AddonFormModal v-model:open="showForm" :solution-id="ctx.solutionId.value" :addon="editing" @saved="load" />
  </SolutionPage>
</template>
