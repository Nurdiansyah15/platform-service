<script setup lang="ts">
import type { AuditLogResponse } from '~/types/api'

// Daftar jejak audit, dipakai halaman company dan platform.
const props = defineProps<{ path: string | null; admin?: boolean }>()
const { t } = useI18n()

const action = ref<string | undefined>(undefined)
const list = useListQuery<AuditLogResponse>(() => props.path, { filters: { action }, syncUrl: true })
const groups = computed(() => auditGroups(props.admin))
const selected = ref<AuditLogResponse | null>(null)

const rows = computed<[string, string | null][]>(() => {
  const s = selected.value
  if (!s) return []
  return [
    [t('auditLogList.fields.time'), formatDateTime(s.created_at)],
    [t('auditLogList.fields.actionCode'), s.action],
    [t('auditLogList.fields.actor'), auditActorLabel(s)],
    [t('auditLogList.fields.actorId'), s.actor_id],
    [t('auditLogList.fields.target'), s.target_name ?? s.target_type],
    [t('auditLogList.fields.targetId'), s.target_id],
    [t('auditLogList.fields.ip'), s.ip],
    [t('auditLogList.fields.device'), s.user_agent],
    [t('auditLogList.fields.requestId'), s.request_id],
    ...(props.admin ? [[t('auditLogList.fields.companyId'), s.company_id], [t('auditLogList.fields.solutionId'), s.solution_id]] as [string, string | null][] : []),
  ]
})
</script>

<template>
  <div class="space-y-4">
    <USelect v-model="action" :items="groups" :placeholder="t('audit.group.all')" class="w-52" />

    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value"
      :actions="[{ label: t('common.retry'), color: 'neutral', variant: 'outline', onClick: list.reload }]" />

    <div v-if="list.loading.value && !list.items.value.length" class="space-y-2">
      <USkeleton v-for="i in 4" :key="i" class="h-14 w-full" />
    </div>
    <UEmpty v-else-if="!list.items.value.length && !list.error.value" icon="i-lucide-scroll-text" :title="t('auditLogList.empty')" variant="naked" />
    <ul v-else class="divide-y divide-default rounded-lg border border-default">
      <li v-for="log in list.items.value" :key="log.id">
        <button type="button" class="flex w-full flex-wrap items-center justify-between gap-2 px-4 py-3 text-left hover:bg-elevated/50" @click="selected = log">
          <span class="min-w-0">
            <span class="block font-medium text-highlighted">
              {{ auditActionLabel(log.action) }}<template v-if="log.target_name">: {{ log.target_name }}</template>
            </span>
            <span class="block text-xs text-muted">
              {{ auditActorLabel(log) }}<template v-if="log.ip"> · {{ log.ip }}</template>
            </span>
          </span>
          <span class="text-xs text-muted">{{ formatDateTime(log.created_at) }}</span>
        </button>
      </li>
    </ul>

    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal :open="!!selected" :title="selected ? auditActionLabel(selected.action) : ''" @update:open="selected = null">
      <template #body>
        <dl class="space-y-2 text-sm">
          <template v-for="[label, value] in rows" :key="label">
            <div v-if="value" class="grid grid-cols-3 gap-2">
              <dt class="text-muted">{{ label }}</dt>
              <dd class="col-span-2 break-words text-highlighted">{{ value }}</dd>
            </div>
          </template>
        </dl>
        <pre v-if="selected && Object.keys(selected.metadata).length" class="mt-4 overflow-x-auto rounded-md bg-elevated p-3 text-xs">{{ JSON.stringify(selected.metadata, null, 2) }}</pre>
      </template>
    </UModal>
  </div>
</template>
