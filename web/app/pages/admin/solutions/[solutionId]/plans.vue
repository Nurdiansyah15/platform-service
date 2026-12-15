<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { PlanResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const { t } = useI18n()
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
    error.value = (err as { message?: string }).message || t('page.adminSolutionPlans.loadFailed')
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
    title: t('page.adminSolutionPlans.confirm.archive.title', { name: p.name }),
    description: t('page.adminSolutionPlans.confirm.archive.description'),
    confirmLabel: t('page.adminSolutionPlans.actions.archive'),
    danger: true,
    typeToConfirm: p.code,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/plans/${p.id}`)
    toast.add({ title: t('page.adminSolutionPlans.toast.archived'), color: 'success' })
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
      { label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openForm(p) },
      { label: t('page.adminSolutionPlans.actions.apply'), icon: 'i-lucide-refresh-cw', onSelect: () => { applying.value = p } },
    ],
    [{ label: t('page.adminSolutionPlans.actions.archive'), icon: 'i-lucide-archive', color: 'error', onSelect: () => archive(p) }],
  ]
}

const flags = (p: PlanResponse) => [
  p.is_default && t('page.adminSolutionPlans.flags.default'), p.is_featured && t('page.adminSolutionPlans.flags.featured'), p.self_service && t('page.adminSolutionPlans.flags.selfService'), !p.is_public && t('page.adminSolutionPlans.flags.notPublic'),
].filter((f): f is string => !!f)

const columns = computed<TableColumn<PlanResponse>[]>(() => [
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
    header: t('page.adminSolutionPlans.columns.price'),
    cell: ({ row }) => row.original.price_model === 'custom'
      ? t('page.adminSolutionPlans.customPrice')
      : h('div', row.original.cycles.filter(c => c.is_active).map(c =>
          h('p', t(row.original.price_model === 'per_unit' ? 'page.adminSolutionPlans.pricePerUnit' : 'page.adminSolutionPlans.price',
            { price: formatPrice(c.price, row.original.currency), cycle: cycleLabel(c.months) })))),
  },
  { accessorKey: 'trial_days', header: 'Trial', cell: ({ row }) => row.original.trial_days ? t('page.adminSolutionPlans.trialDays', { n: row.original.trial_days }, row.original.trial_days) : '—' },
  {
    id: 'flags',
    header: t('page.adminSolutionPlans.columns.flags'),
    cell: ({ row }) => h('div', { class: 'flex flex-wrap gap-1' },
      flags(row.original).map(f => h(UBadge, { size: 'xs', color: 'neutral', variant: 'outline' }, () => f))),
  },
  { accessorKey: 'is_active', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.is_active ? 'active' : 'inactive' }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') }))),
  },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionPlans.title')" :trail="[{ label: t('page.adminSolutionPlans.title') }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">{{ t('page.adminSolutionPlans.create') }}</UButton>
    </template>

    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <UTable :data="plans" :columns="columns" :loading="loading" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-package" :title="t('page.adminSolutionPlans.empty')" variant="naked" />
      </template>
    </UTable>

    <SectionCard
      v-if="plans.length"
      :title="t('page.adminSolutionPlans.benefits.title')"
      :description="t('page.adminSolutionPlans.benefits.description')"
    >
      <BenefitMatrix kind="plans" :solution-id="ctx.solutionId.value" :items="plans" />
    </SectionCard>

    <PlanFormModal v-model:open="showForm" :solution-id="ctx.solutionId.value" :plan="editing" @saved="load" />
    <PlanApplyModal v-model:plan="applying" />
  </SolutionPage>
</template>
