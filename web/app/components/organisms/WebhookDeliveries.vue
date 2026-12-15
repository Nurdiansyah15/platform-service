<script setup lang="ts">
import type { WebhookDeliveryResponse, WebhookResponse } from '~/types/api'

// Riwayat pengiriman satu webhook beserta kirim ulang manual.
const webhook = defineModel<WebhookResponse | null>('webhook', { required: true })
const open = computed({
  get: () => !!webhook.value,
  set: (v) => { if (!v) webhook.value = null },
})

const { t } = useI18n()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const status = ref<string | undefined>()
const list = useListQuery<WebhookDeliveryResponse>(
  () => (webhook.value ? `/api/v1/webhooks/${webhook.value.id}/deliveries` : null),
  { filters: { status } },
)
const busy = ref<string | null>(null)

async function retry(d: WebhookDeliveryResponse) {
  busy.value = d.id
  try {
    await api.post(`/api/v1/webhook-deliveries/${d.id}/retry`)
    toast.add({ title: t('webhookDeliveries.toast.retried'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  } finally {
    busy.value = null
  }
}
</script>

<template>
  <USlideover v-model:open="open" :title="t('webhookDeliveries.title')" :description="webhook?.url">
    <template #body>
      <div class="space-y-4">
        <USelect v-model="status" :items="statusOptions(['pending', 'success', 'failed', 'dead'])" :placeholder="t('status.all')" class="w-40" />
        <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />
        <UEmpty v-if="!list.loading.value && !list.items.value.length" icon="i-lucide-history" :title="t('webhookDeliveries.empty')" variant="naked" />
        <ul class="divide-y divide-default">
          <li v-for="d in list.items.value" :key="d.id" class="flex items-start justify-between gap-3 py-3">
            <div class="min-w-0 space-y-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-sm font-medium text-highlighted">{{ d.event_type }}</span>
                <StatusBadge :status="d.status" size="xs" />
              </div>
              <p class="text-xs text-muted">
                {{ formatRelative(d.occurred_at) }} · {{ t('webhookDeliveries.attempts', { n: d.attempt_count }, d.attempt_count) }}
                <template v-if="d.last_response_code"> · HTTP {{ d.last_response_code }}</template>
              </p>
              <p v-if="d.last_error && d.status !== 'success'" class="truncate text-xs text-error" :title="d.last_error">{{ d.last_error }}</p>
              <p class="truncate font-mono text-xs text-dimmed">{{ d.event_id }}</p>
            </div>
            <UButton
              v-if="d.status !== 'pending'"
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-rotate-cw"
              :loading="busy === d.id"
              :disabled="webhook?.status !== 'active'"
              @click="retry(d)"
            >
              {{ t('webhookDeliveries.retry') }}
            </UButton>
          </li>
        </ul>
        <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />
      </div>
    </template>
  </USlideover>
</template>
