<script setup lang="ts">
import type { ImportListItem, ImportRefItem, ImportResponse } from '~/types/api'

// Detail satu impor: run terakhir (jumlah per entitas, peringatan per path) dan pemetaan ref.
const item = defineModel<ImportListItem | null>('item', { required: true })
const props = defineProps<{ solutionId: string }>()
const open = computed({
  get: () => !!item.value,
  set: (v) => { if (!v) item.value = null },
})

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
    toastError(err, 'Gagal memuat detail impor')
  } finally {
    loading.value = false
  }
}, { immediate: true })

const entityType = ref<string | undefined>()
const refs = useListQuery<ImportRefItem>(() => (base.value ? `${base.value}/refs` : null), { filters: { entity_type: entityType } })

const ENTITY_LABEL: Record<string, string> = {
  company: 'Company', branches: 'Cabang', roles: 'Role', users: 'User', assignments: 'Penugasan',
  branch: 'Cabang', role: 'Role', user: 'User', assignment: 'Penugasan',
}
const ACTION_LABEL: Record<string, string> = {
  created: 'dibuat', linked: 'ditautkan', matched: 'dicocokkan', updated: 'diubah', unchanged: 'tetap',
  missing_kept: 'hilang (dipertahankan)', removed: 'dicabut',
}
const entityOptions = [
  { label: 'Semua jenis', value: undefined as string | undefined },
  ...['company', 'branch', 'role', 'user', 'assignment'].map(t => ({ label: ENTITY_LABEL[t] ?? t, value: t as string | undefined })),
]
const countRows = computed(() => Object.entries(detail.value?.counts ?? {}).map(([entity, actions]) => ({
  entity: ENTITY_LABEL[entity] ?? entity,
  actions: Object.entries(actions).filter(([, n]) => n > 0).map(([a, n]) => `${n} ${ACTION_LABEL[a] ?? a}`).join(', ') || '—',
})))
const tabs = [
  { label: 'Run terakhir', slot: 'run' as const, icon: 'i-lucide-activity' },
  { label: 'Refs', slot: 'refs' as const, icon: 'i-lucide-link' },
]
</script>

<template>
  <USlideover v-model:open="open" title="Detail impor" :description="item ? `${item.source_instance} · company ${item.company_ref}` : undefined" class="sm:max-w-xl">
    <template #body>
      <UTabs :items="tabs" variant="link" class="w-full">
        <template #run>
          <div v-if="loading" class="py-6"><USkeleton class="h-24 w-full" /></div>
          <div v-else-if="detail" class="space-y-5 py-2">
            <dl class="grid grid-cols-2 gap-x-4 gap-y-2 text-sm">
              <dt class="text-muted">Status</dt>
              <dd><StatusBadge :status="detail.status" size="xs" /></dd>
              <dt class="text-muted">Run</dt>
              <dd class="tabular-nums">{{ detail.run }}</dd>
              <dt class="text-muted">Diekspor</dt>
              <dd>{{ formatDateTime(detail.exported_at) }}</dd>
              <dt class="text-muted">Dibuat</dt>
              <dd>{{ formatDateTime(detail.created_at) }}</dd>
              <template v-if="detail.completed_at">
                <dt class="text-muted">Selesai</dt>
                <dd>{{ formatDateTime(detail.completed_at) }}</dd>
              </template>
              <template v-if="detail.reverted_at">
                <dt class="text-muted">Di-revert</dt>
                <dd>{{ formatDateTime(detail.reverted_at) }}</dd>
              </template>
              <dt class="text-muted">Company</dt>
              <dd><ULink :to="`/companies/${detail.company_id}`" class="text-primary">Buka company</ULink></dd>
              <dt class="text-muted">Hash bundle</dt>
              <dd><CopyText :value="detail.bundle_hash" mono /></dd>
            </dl>

            <section class="space-y-2">
              <h3 class="text-sm font-semibold text-highlighted">Jumlah</h3>
              <ul class="divide-y divide-default rounded-lg border border-default text-sm">
                <li v-for="r in countRows" :key="r.entity" class="flex justify-between gap-3 px-3 py-2">
                  <span class="text-muted">{{ r.entity }}</span>
                  <span class="text-right">{{ r.actions }}</span>
                </li>
              </ul>
            </section>

            <section class="space-y-2">
              <h3 class="text-sm font-semibold text-highlighted">Peringatan</h3>
              <p v-if="!detail.warnings.length" class="text-sm text-muted">Tidak ada peringatan.</p>
              <ul v-else class="space-y-1 text-sm">
                <li v-for="w in detail.warnings" :key="w.path + w.code" class="flex flex-wrap items-center gap-2">
                  <code class="text-xs text-muted">{{ w.path }}</code>
                  <UBadge size="xs" color="warning" variant="subtle">{{ w.code }}</UBadge>
                </li>
              </ul>
              <p class="text-xs text-dimmed">Arti tiap kode ada di panduan Impor company. Galat yang menolak bundle tidak disimpan; solution menerimanya di respons apply / dry run.</p>
            </section>
          </div>
        </template>

        <template #refs>
          <div class="space-y-3 py-2">
            <USelect v-model="entityType" :items="entityOptions" placeholder="Semua jenis" class="w-44" />
            <UAlert v-if="refs.error.value" color="error" variant="subtle" :title="refs.error.value" />
            <UEmpty v-if="!refs.loading.value && !refs.items.value.length" icon="i-lucide-link" title="Tidak ada pemetaan" variant="naked" />
            <ul class="divide-y divide-default">
              <li v-for="r in refs.items.value" :key="r.entity_type + r.external_ref" class="space-y-1 py-2">
                <div class="flex flex-wrap items-center gap-2 text-sm">
                  <span class="text-muted">{{ ENTITY_LABEL[r.entity_type] }}</span>
                  <span class="truncate font-medium text-highlighted" :title="r.external_ref">{{ r.external_ref }}</span>
                  <UBadge size="xs" :color="r.origin === 'created' ? 'primary' : 'neutral'" variant="outline">
                    {{ r.origin === 'created' ? 'dibuat' : 'ditautkan' }}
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
