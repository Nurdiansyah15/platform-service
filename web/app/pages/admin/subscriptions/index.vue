<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { SolutionResponse, SubscriptionResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const { t } = useI18n()
const fetchAll = useFetchAll()
const toast = useToast()
const status = ref<string | undefined>()
const solutionId = ref<string | undefined>()
const list = useListQuery<SubscriptionResponse>('/api/v1/subscriptions', { filters: { status, solution_id: solutionId }, syncUrl: true })
const showCreate = ref(false)

const solutions = ref<SolutionResponse[]>([])
onMounted(async () => {
  try {
    solutions.value = await fetchAll<SolutionResponse>('/api/v1/solutions')
  } catch {
    solutions.value = []
  }
})
const solutionItems = computed(() => [
  { label: t('page.adminSubscriptions.allSolutions'), value: undefined as string | undefined },
  ...solutions.value.map(s => ({ label: s.name, value: s.id as string | undefined })),
])

const StatusBadge = resolveComponent('StatusBadge')
const UIcon = resolveComponent('UIcon')
const columns = computed<TableColumn<SubscriptionResponse>[]>(() => [
  { accessorKey: 'company_name', header: t('page.adminSubscriptions.columns.company'), cell: ({ row }) => h('p', { class: 'font-medium text-highlighted' }, row.original.company_name) },
  { accessorKey: 'solution_name', header: t('page.adminSubscriptions.columns.solution') },
  { accessorKey: 'plan_name', header: t('page.adminSubscriptions.columns.plan') },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  { accessorKey: 'current_period_end', header: t('page.adminSubscriptions.columns.periodEnd'), cell: ({ row }) => formatDate(row.original.current_period_end) },
  { id: 'go', cell: () => h('div', { class: 'text-right' }, h(UIcon, { name: 'i-lucide-chevron-right', class: 'size-4 text-dimmed' })) },
])

function onCreated(s: SubscriptionResponse) {
  toast.add({ title: t('page.adminSubscriptions.toast.created'), color: 'success' })
  navigateTo(`/admin/subscriptions/${s.id}`)
}
</script>

<template>
  <AppPage :title="t('nav.subscriptions')" :description="t('page.adminSubscriptions.description')">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="showCreate = true">{{ t('page.adminSubscriptions.create') }}</UButton>
    </template>
    <div class="flex flex-wrap gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.adminSubscriptions.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="solutionId" :items="solutionItems" :placeholder="t('page.adminSubscriptions.allSolutions')" class="w-48" />
      <USelect v-model="status" :items="statusOptions(['trialing', 'active', 'past_due', 'canceled', 'expired'])" :placeholder="t('status.all')" class="w-44" />
    </div>
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />
    <UTable
      :data="list.items.value"
      :columns="columns"
      :loading="list.loading.value"
      class="rounded-lg border border-default"
      :ui="{ tr: 'cursor-pointer' }"
      @select="(_e: Event, row: { original: SubscriptionResponse }) => navigateTo(`/admin/subscriptions/${row.original.id}`)"
    >
      <template #empty>
        <UEmpty icon="i-lucide-package" :title="t('page.adminSubscriptions.empty')" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />
    <SubscriptionCreateModal v-model:open="showCreate" @created="onCreated" />
  </AppPage>
</template>
