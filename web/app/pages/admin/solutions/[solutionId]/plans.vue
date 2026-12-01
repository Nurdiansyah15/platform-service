<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { PlanResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const plans = ref<PlanResponse[]>([])
const loading = ref(false)
const error = ref('')
async function load() {
  loading.value = true
  error.value = ''
  try {
    plans.value = await fetchAll<PlanResponse>(`/api/v1/solutions/${ctx.solutionId.value}/plans`)
  } catch (err) {
    error.value = (err as { message?: string }).message || 'Gagal memuat plan'
  } finally {
    loading.value = false
  }
}
watch(ctx.solutionId, load, { immediate: true })

const showForm = ref(false)
const editing = ref<PlanResponse | null>(null)
const applying = ref<PlanResponse | null>(null)
function openForm(p: PlanResponse | null) {
  editing.value = p
  showForm.value = true
}

async function archive(p: PlanResponse) {
  const ok = await confirm({
    title: `Arsipkan ${p.name}?`,
    description: 'Plan tidak dapat dipakai lagi dan tidak dapat dikembalikan. Riwayat langganannya tetap tersimpan.',
    confirmLabel: 'Arsipkan',
    danger: true,
    typeToConfirm: p.code,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/plans/${p.id}`)
    toast.add({ title: 'Plan diarsipkan', color: 'success' })
    load()
  } catch (err) {
    toastError(err)
  }
}

const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

function rowActions(p: PlanResponse): DropdownMenuItem[][] {
  return [
    [
      { label: 'Ubah', icon: 'i-lucide-pencil', onSelect: () => openForm(p) },
      { label: 'Terapkan ke langganan', icon: 'i-lucide-refresh-cw', onSelect: () => { applying.value = p } },
    ],
    [{ label: 'Arsipkan', icon: 'i-lucide-archive', color: 'error', onSelect: () => archive(p) }],
  ]
}

const flags = (p: PlanResponse) => [
  p.is_default && 'Default', p.is_featured && 'Unggulan', p.self_service && 'Self-service', !p.is_public && 'Tidak publik',
].filter((f): f is string => !!f)

const columns: TableColumn<PlanResponse>[] = [
  {
    accessorKey: 'name',
    header: 'Plan',
    cell: ({ row }) => h('div', [
      h('p', { class: 'font-medium text-highlighted' }, row.original.name),
      h('p', { class: 'font-mono text-xs text-muted' }, row.original.code),
    ]),
  },
  {
    id: 'price',
    header: 'Harga',
    cell: ({ row }) => row.original.price_model === 'custom'
      ? 'Lewat kesepakatan'
      : h('div', row.original.cycles.filter(c => c.is_active).map(c =>
          h('p', `${formatPrice(c.price, row.original.currency)} ${cycleLabel(c.months)}${row.original.price_model === 'per_unit' ? ' per unit' : ''}`))),
  },
  { accessorKey: 'trial_days', header: 'Trial', cell: ({ row }) => row.original.trial_days ? `${row.original.trial_days} hari` : '—' },
  {
    id: 'flags',
    header: 'Penanda',
    cell: ({ row }) => h('div', { class: 'flex flex-wrap gap-1' },
      flags(row.original).map(f => h(UBadge, { size: 'xs', color: 'neutral', variant: 'outline' }, () => f))),
  },
  { accessorKey: 'is_active', header: 'Status', cell: ({ row }) => h(StatusBadge, { status: row.original.is_active ? 'active' : 'inactive' }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': 'Aksi' }))),
  },
]
</script>

<template>
  <SolutionPage title="Plan" :trail="[{ label: 'Plan' }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">Buat plan</UButton>
    </template>

    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <UTable :data="plans" :columns="columns" :loading="loading" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-package" title="Belum ada plan" variant="naked" />
      </template>
    </UTable>

    <SectionCard
      v-if="plans.length"
      title="Benefit per plan"
      description="Perubahan berlaku untuk langganan baru. Untuk langganan berjalan, pakai Terapkan ke langganan."
    >
      <BenefitMatrix kind="plans" :solution-id="ctx.solutionId.value" :items="plans" />
    </SectionCard>

    <PlanFormModal v-model:open="showForm" :solution-id="ctx.solutionId.value" :plan="editing" @saved="load" />
    <PlanApplyModal v-model:plan="applying" />
  </SolutionPage>
</template>
