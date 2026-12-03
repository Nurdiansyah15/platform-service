<script setup lang="ts">
import type { SolutionBranchResponse, UsageItemResponse } from '~/types/api'

// Cabang company yang aktif di satu aplikasi ber-batas cabang (benefit jumlah cabang yang ditegakkan).
// Aplikasi hanya memakai cabang aktif; batas plan yang turun tidak menonaktifkan cabang yang sudah aktif.
const props = defineProps<{ companyId: string; solutionId: string; usage: UsageItemResponse }>()
const emit = defineEmits<{ changed: [] }>()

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
    toastError(err, 'Gagal memuat cabang aplikasi')
  } finally {
    loading.value = false
  }
}
watch(path, load, { immediate: true })

const canToggle = (b: SolutionBranchResponse) => perms.canInBranch('branch.manage', b.branch_id)
const disabledReason = (b: SolutionBranchResponse) => {
  if (!canToggle(b)) return 'Kamu tidak punya izin mengelola cabang ini.'
  if (!b.active && b.status !== 'active') return 'Cabang tidak aktif di perusahaan.'
  if (!b.active && full.value) return 'Batas cabang plan sudah tercapai.'
  return ''
}

async function toggle(b: SolutionBranchResponse, on: boolean) {
  if (!on) {
    const ok = await confirm({
      title: `Nonaktifkan ${b.name} di aplikasi?`,
      description: 'Pengguna yang sedang memakai cabang ini di aplikasi harus memilih cabang lain.',
      confirmLabel: 'Nonaktifkan',
      danger: true,
    })
    if (!ok) return
  }
  busy.value = b.branch_id
  try {
    if (on) await api.put(`${path.value}/${b.branch_id}`)
    else await api.del(`${path.value}/${b.branch_id}`)
    toast.add({ title: on ? 'Cabang diaktifkan' : 'Cabang dinonaktifkan', color: 'success' })
    emit('changed')
  } catch (err) {
    toastError(err, 'Gagal mengubah cabang aplikasi')
  } finally {
    busy.value = null
    await load()
  }
}
</script>

<template>
  <SectionCard
    title="Cabang aktif"
    icon="i-lucide-store"
    :description="limited
      ? `Aplikasi hanya dapat dipakai di cabang yang aktif: ${activeCount}${limit === null ? '' : ` dari ${limit}`} cabang.`
      : 'Aplikasi belum membatasi cabang; semua cabang perusahaan aktif.'"
  >
    <USkeleton v-if="loading && !branches.length" class="h-24 w-full" />
    <template v-else>
      <UAlert
        v-if="limited && over"
        color="warning"
        variant="subtle"
        icon="i-lucide-triangle-alert"
        title="Cabang aktif melebihi batas plan"
        :description="`Cabang yang sudah aktif tetap berjalan, tetapi cabang lain tidak dapat diaktifkan sampai jumlahnya di bawah ${limit}.`"
      />
      <UEmpty v-if="!branches.length" icon="i-lucide-store" title="Belum ada cabang" variant="naked" />
      <ul v-else class="divide-y divide-default">
        <li v-for="b in branches" :key="b.branch_id" class="flex items-center justify-between gap-3 py-2.5">
          <div class="min-w-0">
            <p class="truncate text-sm text-highlighted">{{ b.name }}</p>
            <p class="text-xs text-muted">
              <span class="font-mono">{{ b.code }}</span>
              <template v-if="b.status !== 'active'"> · <StatusBadge :status="b.status" /></template>
              <template v-if="b.active && b.activated_at"> · aktif sejak {{ formatDate(b.activated_at) }}</template>
            </p>
          </div>
          <UTooltip v-if="limited" :text="disabledReason(b)" :disabled="!disabledReason(b) || b.active">
            <USwitch
              :model-value="b.active"
              :loading="busy === b.branch_id"
              :disabled="!!busy || !canToggle(b) || (!b.active && !!disabledReason(b))"
              :aria-label="`Cabang ${b.name} aktif di aplikasi`"
              @update:model-value="(v: boolean) => toggle(b, v)"
            />
          </UTooltip>
          <UBadge v-else color="neutral" variant="subtle">Aktif</UBadge>
        </li>
      </ul>
    </template>
  </SectionCard>
</template>
