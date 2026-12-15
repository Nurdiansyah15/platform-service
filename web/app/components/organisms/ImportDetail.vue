<script setup lang="ts">
import type { ImportListItem, ImportRefItem, ImportResponse } from '~/types/api'

// Detail satu impor: run terakhir (jumlah per entitas, peringatan per path) dan pemetaan ref.
const item = defineModel<ImportListItem | null>('item', { required: true })
const props = defineProps<{ solutionId: string }>()
const open = computed({
  get: () => !!item.value,
  set: (v) => { if (!v) item.value = null },
})

const { t, te } = useI18n()
const api = useApi()
const { toastError } = useApiError()
const base = computed(() => item.value ? `/api/v1/solutions/${props.solutionId}/imports/${item.value.import_id}` : null)

const detail = ref<ImportResponse | null>(null)
const loading = ref(false)
watch(base, async (url) => {
  detail.value = null
  if (!url) return
  loading.value = true
  try {
    detail.value = (await api.get<ImportResponse>(url)).data
  } catch (err) {
    toastError(err, t('importDetail.toast.loadFailed'))
  } finally {
    loading.value = false
  }
}, { immediate: true })

const entityType = ref<string | undefined>()
const refs = useListQuery<ImportRefItem>(() => (base.value ? `${base.value}/refs` : null), { filters: { entity_type: entityType } })

// Jenis entitas (jamak dari counts dan tunggal dari refs) → key label.
const ENTITY_KEY: Record<string, string> = {
  company: 'company', branches: 'branch', roles: 'role', users: 'user', assignments: 'assignment',
  branch: 'branch', role: 'role', user: 'user', assignment: 'assignment',
}
const entityLabel = (e: string) => (ENTITY_KEY[e] ? t(`importDetail.entity.${ENTITY_KEY[e]}`) : e)
const actionCount = (a: string, n: number) => (te(`importDetail.action.${a}`) ? t(`importDetail.action.${a}`, { n }) : `${n} ${a}`)
const entityOptions = computed(() => [
  { label: t('importDetail.allTypes'), value: undefined as string | undefined },
  ...['company', 'branch', 'role', 'user', 'assignment'].map(e => ({ label: entityLabel(e), value: e as string | undefined })),
])
const countRows = computed(() => Object.entries(detail.value?.counts ?? {}).map(([entity, actions]) => ({
  entity: entityLabel(entity),
  actions: Object.entries(actions).filter(([, n]) => n > 0).map(([a, n]) => actionCount(a, n)).join(', ') || '—',
})))
const tabs = computed(() => [
  { label: t('importDetail.tabs.run'), slot: 'run' as const, icon: 'i-lucide-activity' },
  { label: t('importDetail.tabs.refs'), slot: 'refs' as const, icon: 'i-lucide-link' },
])
</script>

<template>
  <USlideover v-model:open="open" :title="t('importDetail.title')" :description="item ? `${item.source_instance} · company ${item.company_ref}` : undefined" class="sm:max-w-xl">
    <template #body>
      <UTabs :items="tabs" variant="link" class="w-full">
        <template #run>
          <div v-if="loading" class="py-6"><USkeleton class="h-24 w-full" /></div>
          <div v-else-if="detail" class="space-y-5 py-2">
            <dl class="grid grid-cols-2 gap-x-4 gap-y-2 text-sm">
              <dt class="text-muted">{{ t('common.status') }}</dt>
              <dd><StatusBadge :status="detail.status" size="xs" /></dd>
              <dt class="text-muted">Run</dt>
              <dd class="tabular-nums">{{ detail.run }}</dd>
              <dt class="text-muted">{{ t('importDetail.fields.exportedAt') }}</dt>
              <dd>{{ formatDateTime(detail.exported_at) }}</dd>
              <dt class="text-muted">{{ t('common.createdAt') }}</dt>
              <dd>{{ formatDateTime(detail.created_at) }}</dd>
              <template v-if="detail.completed_at">
                <dt class="text-muted">{{ t('status.completed') }}</dt>
                <dd>{{ formatDateTime(detail.completed_at) }}</dd>
              </template>
              <template v-if="detail.reverted_at">
                <dt class="text-muted">{{ t('status.reverted') }}</dt>
                <dd>{{ formatDateTime(detail.reverted_at) }}</dd>
              </template>
              <dt class="text-muted">Company</dt>
              <dd><ULink :to="`/companies/${detail.company_id}`" class="text-primary">{{ t('importDetail.openCompany') }}</ULink></dd>
              <dt class="text-muted">{{ t('importDetail.fields.bundleHash') }}</dt>
              <dd><CopyText :value="detail.bundle_hash" mono /></dd>
            </dl>

            <section class="space-y-2">
              <h3 class="text-sm font-semibold text-highlighted">{{ t('importDetail.counts') }}</h3>
              <ul class="divide-y divide-default rounded-lg border border-default text-sm">
                <li v-for="r in countRows" :key="r.entity" class="flex justify-between gap-3 px-3 py-2">
                  <span class="text-muted">{{ r.entity }}</span>
                  <span class="text-right">{{ r.actions }}</span>
                </li>
              </ul>
            </section>

            <section class="space-y-2">
              <h3 class="text-sm font-semibold text-highlighted">{{ t('importDetail.warnings.title') }}</h3>
              <p v-if="!detail.warnings.length" class="text-sm text-muted">{{ t('importDetail.warnings.empty') }}</p>
              <ul v-else class="space-y-1 text-sm">
                <li v-for="w in detail.warnings" :key="w.path + w.code" class="flex flex-wrap items-center gap-2">
                  <code class="text-xs text-muted">{{ w.path }}</code>
                  <UBadge size="xs" color="warning" variant="subtle">{{ w.code }}</UBadge>
                </li>
              </ul>
              <p class="text-xs text-dimmed">{{ t('importDetail.warnings.help') }}</p>
            </section>
          </div>
        </template>

        <template #refs>
          <div class="space-y-3 py-2">
            <USelect v-model="entityType" :items="entityOptions" :placeholder="t('importDetail.allTypes')" class="w-44" />
            <UAlert v-if="refs.error.value" color="error" variant="subtle" :title="refs.error.value" />
            <UEmpty v-if="!refs.loading.value && !refs.items.value.length" icon="i-lucide-link" :title="t('importDetail.refsEmpty')" variant="naked" />
            <ul class="divide-y divide-default">
              <li v-for="r in refs.items.value" :key="r.entity_type + r.external_ref" class="space-y-1 py-2">
                <div class="flex flex-wrap items-center gap-2 text-sm">
                  <span class="text-muted">{{ entityLabel(r.entity_type) }}</span>
                  <span class="truncate font-medium text-highlighted" :title="r.external_ref">{{ r.external_ref }}</span>
                  <UBadge size="xs" :color="r.origin === 'created' ? 'primary' : 'neutral'" variant="outline">
                    {{ r.origin === 'created' ? t('importDetail.origin.created') : t('importDetail.origin.linked') }}
                  </UBadge>
                </div>
                <CopyText :value="r.platform_id" mono />
              </li>
            </ul>
            <ListPagination v-model:page="refs.page.value" :meta="refs.meta.value" />
          </div>
        </template>
      </UTabs>
    </template>
  </USlideover>
</template>
