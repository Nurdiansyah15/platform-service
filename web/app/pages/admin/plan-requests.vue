<script setup lang="ts">
import type { PlanRequestResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const { t } = useI18n()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const status = ref<string | undefined>('pending')
const list = useListQuery<PlanRequestResponse>('/api/v1/plan-requests', { filters: { status }, syncUrl: true })
const statusItems = computed(() => [
  { label: t('status.all'), value: undefined as string | undefined },
  { label: t('status.waiting'), value: 'pending' }, { label: t('status.approved'), value: 'approved' },
  { label: t('status.rejected'), value: 'rejected' }, { label: t('page.adminPlanRequests.statusCanceled'), value: 'canceled' },
])

const busy = ref('')

async function approve(r: PlanRequestResponse, force = false) {
  busy.value = r.id
  try {
    await api.post(`/api/v1/plan-requests/${r.id}/approve`, { force })
    toast.add({ title: t('page.adminPlanRequests.toast.approved'), color: 'success' })
  } catch (err) {
    const items = usageExceedsOf(err)
    if (!force && items.length) {
      const ok = await confirm({
        title: t('page.adminPlanRequests.confirmUsage.title'),
        description: t('page.adminPlanRequests.confirmUsage.description', { usage: usageExceedsText(items) }),
        confirmLabel: t('page.adminPlanRequests.confirmUsage.confirm'),
        danger: true,
      })
      if (ok) await approve(r, true)
    } else {
      toastError(err, t('page.adminPlanRequests.toast.approveFailed'))
    }
  } finally {
    busy.value = ''
    list.reload()
  }
}

const rejecting = ref<PlanRequestResponse | null>(null)
const rejectOpen = computed({ get: () => !!rejecting.value, set: (v) => { if (!v) rejecting.value = null } })
const reason = ref('')
async function reject() {
  if (!rejecting.value || !reason.value.trim()) return
  busy.value = rejecting.value.id
  try {
    await api.post(`/api/v1/plan-requests/${rejecting.value.id}/reject`, { reason: reason.value.trim() })
    toast.add({ title: t('page.adminPlanRequests.toast.rejected'), color: 'success' })
    rejecting.value = null
    list.reload()
  } catch (err) {
    toastError(err)
  } finally {
    busy.value = ''
  }
}
function openReject(r: PlanRequestResponse) {
  reason.value = ''
  rejecting.value = r
}
</script>

<template>
  <AppPage :title="t('nav.planRequests')" :description="t('page.adminPlanRequests.description')">
    <div class="flex flex-wrap gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.adminPlanRequests.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="status" :items="statusItems" :placeholder="t('status.all')" class="w-44" />
    </div>
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />
    <UEmpty v-else-if="!list.loading.value && !list.items.value.length" icon="i-lucide-inbox" :title="t('page.adminPlanRequests.empty')" variant="naked" />
    <ul v-else class="divide-y divide-default rounded-lg border border-default">
      <li v-for="r in list.items.value" :key="r.id" class="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
        <div class="min-w-0 text-sm">
          <p class="font-medium text-highlighted">{{ r.company_name }} <StatusBadge :status="r.status === 'pending' ? 'waiting' : r.status" /></p>
          <p>{{ r.solution_name }} · {{ r.plan_name }} · {{ formatPrice(r.price, r.currency) }} {{ cycleLabel(r.months) }}</p>
          <p class="text-muted">{{ t('page.adminPlanRequests.requestedBy', { name: r.requested_by_name, date: formatDateTime(r.created_at) }) }}</p>
          <p v-if="r.note" class="mt-1 whitespace-pre-line">{{ r.note }}</p>
          <p v-if="r.decision_note" class="mt-1 text-muted">{{ t('page.adminPlanRequests.decision', { note: r.decision_note }) }}</p>
        </div>
        <div class="flex shrink-0 gap-2">
          <UButton size="sm" color="neutral" variant="ghost" :to="`/companies/${r.company_id}/subscriptions/${r.solution_id}`">{{ t('page.adminPlanRequests.viewSubscription') }}</UButton>
          <template v-if="r.status === 'pending'">
            <UButton size="sm" color="neutral" variant="outline" :disabled="!!busy" @click="openReject(r)">{{ t('page.adminPlanRequests.reject') }}</UButton>
            <UButton size="sm" :loading="busy === r.id" :disabled="!!busy" @click="approve(r)">{{ t('page.adminPlanRequests.approve') }}</UButton>
          </template>
        </div>
      </li>
    </ul>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="rejectOpen" :title="t('page.adminPlanRequests.rejectModal.title')" :description="rejecting ? `${rejecting.company_name} · ${rejecting.plan_name}` : ''">
      <template #body>
        <form class="space-y-4" @submit.prevent="reject">
          <UFormField :label="t('page.adminPlanRequests.rejectModal.reason')" required :help="t('page.adminPlanRequests.rejectModal.reasonHelp')">
            <UTextarea v-model="reason" :rows="3" maxlength="1000" class="w-full" autofocus />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="rejectOpen = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" color="error" :disabled="!reason.trim()" :loading="!!busy">{{ t('page.adminPlanRequests.rejectModal.title') }}</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </AppPage>
</template>
