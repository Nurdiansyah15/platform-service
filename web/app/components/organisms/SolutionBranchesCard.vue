<script setup lang="ts">
import type { SolutionBranchResponse, UsageItemResponse } from '~/types/api'

// Cabang company yang aktif di satu aplikasi ber-batas cabang (benefit jumlah cabang yang ditegakkan).
// Aplikasi hanya memakai cabang aktif; batas plan yang turun tidak menonaktifkan cabang yang sudah aktif.
const props = defineProps<{ companyId: string; solutionId: string; usage: UsageItemResponse }>()
const emit = defineEmits<{ changed: [] }>()

const { t } = useI18n()
const api = useApi()
const toast = useToast()
const perms = useCompanyPermissions()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const branches = ref<SolutionBranchResponse[]>([])
const loading = ref(true)
const busy = ref<string | null>(null)
const path = computed(() => `/api/v1/companies/${props.companyId}/solutions/${props.solutionId}/branches`)

const limited = computed(() => branches.value.some(b => b.limited))
const activeCount = computed(() => branches.value.filter(b => b.active).length)
const limit = computed(() => (props.usage.unlimited ? null : Number(props.usage.limit ?? 0)))
const full = computed(() => limit.value !== null && activeCount.value >= limit.value)
const over = computed(() => limit.value !== null && activeCount.value > limit.value)

async function load() {
  loading.value = true
  try {
    const res = await api.get<SolutionBranchResponse[]>(path.value, { query: { limit: 100, sort_by: 'name' } })
    branches.value = res.data
  } catch (err) {
    toastError(err, t('solutionBranchesCard.toast.loadFailed'))
  } finally {
    loading.value = false
  }
}
watch(path, load, { immediate: true })

const canToggle = (b: SolutionBranchResponse) => perms.canInBranch('branch.manage', b.branch_id)
const disabledReason = (b: SolutionBranchResponse) => {
  if (!canToggle(b)) return t('solutionBranchesCard.disabled.noPermission')
  if (!b.active && b.status !== 'active') return t('solutionBranchesCard.disabled.inactive')
  if (!b.active && full.value) return t('solutionBranchesCard.disabled.limitReached')
  return ''
}

async function toggle(b: SolutionBranchResponse, on: boolean) {
  if (!on) {
    const ok = await confirm({
      title: t('solutionBranchesCard.confirmDeactivate.title', { name: b.name }),
      description: t('solutionBranchesCard.confirmDeactivate.description'),
      confirmLabel: t('solutionBranchesCard.confirmDeactivate.confirm'),
      danger: true,
    })
    if (!ok) return
  }
  busy.value = b.branch_id
  try {
    if (on) await api.put(`${path.value}/${b.branch_id}`)
    else await api.del(`${path.value}/${b.branch_id}`)
    toast.add({ title: on ? t('solutionBranchesCard.toast.activated') : t('solutionBranchesCard.toast.deactivated'), color: 'success' })
    emit('changed')
  } catch (err) {
    toastError(err, t('solutionBranchesCard.toast.toggleFailed'))
  } finally {
    busy.value = null
    await load()
  }
}
</script>

<template>
  <SectionCard
    :title="t('solutionBranchesCard.title')"
    icon="i-lucide-store"
    :description="limited
      ? (limit === null
        ? t('solutionBranchesCard.limitedCount', { active: activeCount })
        : t('solutionBranchesCard.limitedOf', { active: activeCount, limit }))
      : t('solutionBranchesCard.unlimited')"
  >
    <USkeleton v-if="loading && !branches.length" class="h-24 w-full" />
    <template v-else>
      <UAlert
        v-if="limited && over"
        color="warning"
        variant="subtle"
        icon="i-lucide-triangle-alert"
        :title="t('solutionBranchesCard.over.title')"
        :description="t('solutionBranchesCard.over.description', { limit: limit ?? 0 })"
      />
      <UEmpty v-if="!branches.length" icon="i-lucide-store" :title="t('solutionBranchesCard.empty')" variant="naked" />
      <ul v-else class="divide-y divide-default">
        <li v-for="b in branches" :key="b.branch_id" class="flex items-center justify-between gap-3 py-2.5">
          <div class="min-w-0">
            <p class="truncate text-sm text-highlighted">{{ b.name }}</p>
            <p class="text-xs text-muted">
              <span class="font-mono">{{ b.code }}</span>
              <template v-if="b.status !== 'active'"> · <StatusBadge :status="b.status" /></template>
              <template v-if="b.active && b.activated_at"> · {{ t('solutionBranchesCard.activeSince', { date: formatDate(b.activated_at) }) }}</template>
            </p>
          </div>
          <UTooltip v-if="limited" :text="disabledReason(b)" :disabled="!disabledReason(b) || b.active">
            <USwitch
              :model-value="b.active"
              :loading="busy === b.branch_id"
              :disabled="!!busy || !canToggle(b) || (!b.active && !!disabledReason(b))"
              :aria-label="t('solutionBranchesCard.switchLabel', { name: b.name })"
              @update:model-value="(v: boolean) => toggle(b, v)"
            />
          </UTooltip>
          <UBadge v-else color="neutral" variant="subtle">{{ t('status.active') }}</UBadge>
        </li>
      </ul>
    </template>
  </SectionCard>
</template>
