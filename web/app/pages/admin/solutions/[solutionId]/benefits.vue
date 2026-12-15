<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { BenefitResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const { t } = useI18n()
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
      title: t('page.adminSolutionBenefits.confirm.deprecate.title', { name: b.name }),
      description: t('page.adminSolutionBenefits.confirm.deprecate.description'),
      confirmLabel: t('page.adminSolutionBenefits.actions.deprecate'),
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/benefits/${b.id}`, { status: next })
    toast.add({ title: t('page.adminSolutionBenefits.toast.updated'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const typeLabel = (type: string) => trOr(`page.adminSolutionBenefits.valueTypes.${type}`, type)
const sourceLabel = (source: string) => source === 'sync' ? t('page.adminSolutionBenefits.sources.sync') : t('page.adminSolutionBenefits.sources.manual')

const columns = computed<TableColumn<BenefitResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: 'Benefit',
    cell: ({ row }) => h('div', [
      h('p', { class: 'font-medium text-highlighted' }, row.original.name),
      h('p', { class: 'font-mono text-xs text-muted' }, row.original.code),
    ]),
  },
  { accessorKey: 'group_name', header: t('page.adminSolutionBenefits.columns.group'), cell: ({ row }) => row.original.group_name ?? '—' },
  { accessorKey: 'value_type', header: t('page.adminSolutionBenefits.columns.valueType'), cell: ({ row }) => typeLabel(row.original.value_type) + (row.original.unit ? ` (${row.original.unit})` : '') },
  { accessorKey: 'source', header: t('page.adminSolutionBenefits.columns.source'), cell: ({ row }) => sourceLabel(row.original.source) },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    cell: ({ row }) => {
      const b = row.original
      if (b.source === 'sync') return null
      return h('div', { class: 'text-right' }, h(UDropdownMenu, {
        items: [[
          { label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openForm(b) },
          b.status === 'active'
            ? { label: t('page.adminSolutionBenefits.actions.deprecate'), icon: 'i-lucide-archive', onSelect: () => setStatus(b, 'deprecated') }
            : { label: t('page.adminSolutionBenefits.actions.activate'), icon: 'i-lucide-play', onSelect: () => setStatus(b, 'active') },
        ]],
        content: { align: 'end' },
      }, () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') })))
    },
  },
])

const sourceItems = computed(() => [
  { label: t('page.adminSolutionBenefits.sources.all'), value: undefined },
  { label: sourceLabel('sync'), value: 'sync' },
  { label: sourceLabel('manual'), value: 'manual' },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionBenefits.title')" :trail="[{ label: t('page.adminSolutionBenefits.title') }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">{{ t('page.adminSolutionBenefits.create') }}</UButton>
    </template>

    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      :description="t('page.adminSolutionBenefits.info')"
    />
    <div class="flex flex-wrap gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.adminSolutionBenefits.searchPlaceholder')" class="w-64" />
      <USelect v-model="status" :items="statusOptions(['active', 'deprecated'])" :placeholder="t('status.all')" class="w-40" />
      <USelect
        v-model="source"
        :items="sourceItems"
        :placeholder="t('page.adminSolutionBenefits.sources.all')"
        class="w-44"
      />
    </div>
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />
    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-list-checks" :title="t('page.adminSolutionBenefits.empty')" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <BenefitFormModal v-model:open="showForm" :solution-id="ctx.solutionId.value" :benefit="editing" @saved="list.reload" />
  </SolutionPage>
</template>
