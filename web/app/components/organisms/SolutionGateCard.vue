<script setup lang="ts">
import type { AppError, EnrollResponse, GatePreviewResponse, PlanResponse, SolutionResponse } from '~/types/api'

// Mewajibkan langganan untuk memakai solution, beserta company yang terdampak dan pendaftarannya.
const props = defineProps<{ solution: SolutionResponse }>()
const emit = defineEmits<{ changed: [mode: SolutionResponse['access_mode']] }>()

const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const base = computed(() => `/api/v1/solutions/${props.solution.id}`)
const gated = computed(() => props.solution.access_mode === 'subscription')
const preview = ref<GatePreviewResponse | null>(null)
const saving = ref(false)

async function loadPreview() {
  try {
    preview.value = (await api.get<GatePreviewResponse>(`${base.value}/gate-preview`)).data
  } catch (err) {
    toastError(err, 'Gagal memeriksa company')
  }
}

const setMode = async (mode: string, confirmed: boolean) =>
  (await api.put<GatePreviewResponse>(`${base.value}/access-mode`, { access_mode: mode, confirm: confirmed })).data

const askBlocked = (n: number) => confirm({
  title: `${n} company akan kehilangan akses`,
  description: 'User company itu dikeluarkan dari solution sampai company berlangganan. Role mereka tetap tersimpan.',
  confirmLabel: 'Wajibkan langganan',
  danger: true,
  typeToConfirm: props.solution.code,
})

async function toggle(on: boolean) {
  const mode = on ? 'subscription' : 'open'
  saving.value = true
  try {
    let res: GatePreviewResponse
    try {
      res = await setMode(mode, false)
    } catch (err) {
      if ((err as Partial<AppError>).status !== 409) throw err
      await loadPreview()
      if (!await askBlocked(preview.value?.blocked_total ?? 0)) return
      res = await setMode(mode, true)
    }
    preview.value = res
    emit('changed', res.access_mode)
    toast.add({ title: on ? 'Langganan diwajibkan' : 'Langganan tidak diwajibkan', color: 'success' })
  } catch (err) {
    toastError(err, 'Gagal mengubah mode akses')
  } finally {
    saving.value = false
  }
}

// ── Pendaftaran company lama ──
const enrollOpen = ref(false)
const plans = ref<PlanResponse[]>([])
const planId = ref<string>()
const report = ref<EnrollResponse | null>(null)
const enrolling = ref(false)

async function openEnroll() {
  report.value = null
  enrollOpen.value = true
  try {
    plans.value = (await api.get<PlanResponse[]>(`${base.value}/plans`, { query: { limit: 100, is_active: true } })).data
      .filter(p => p.is_active)
    planId.value = preview.value?.default_plan_id ?? plans.value[0]?.id
  } catch (err) {
    enrollOpen.value = false
    toastError(err, 'Gagal memuat plan')
  }
}

const enroll = async (dryRun: boolean) =>
  (await api.post<EnrollResponse>(`${base.value}/enroll`, { plan_id: planId.value, dry_run: dryRun })).data

watch(planId, async (id) => {
  report.value = null
  if (!id) return
  try {
    const res = await enroll(true)
    if (planId.value === id) report.value = res
  } catch (err) {
    toastError(err, 'Gagal memeriksa company')
  }
})

async function runEnroll() {
  enrolling.value = true
  try {
    const res = await enroll(false)
    toast.add({
      title: `${res.enrolled} company didaftarkan`,
      description: res.failed.length ? `${res.failed.length} gagal: ${res.failed.map(f => f.company_name).join(', ')}` : undefined,
      color: res.failed.length ? 'warning' : 'success',
    })
    enrollOpen.value = false
    planId.value = undefined
    await loadPreview()
  } catch (err) {
    toastError(err, 'Gagal mendaftarkan company')
  } finally {
    enrolling.value = false
  }
}

watch(enrollOpen, (v) => { if (!v) planId.value = undefined })
watch(() => props.solution.id, loadPreview, { immediate: true })
</script>

<template>
  <div class="space-y-4">
    <USwitch
      :model-value="gated"
      :loading="saving"
      :disabled="saving"
      label="Wajibkan langganan"
      description="Hanya company yang berlangganan dapat memakai solution ini. Console tidak terpengaruh."
      @update:model-value="toggle"
    />
    <UAlert
      v-if="preview && !preview.default_plan_id && !gated"
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      title="Belum ada plan default"
      description="Tandai satu plan sebagai default sebelum mewajibkan langganan."
    />
    <div v-if="preview?.blocked_total" class="space-y-2">
      <UAlert
        color="warning"
        variant="subtle"
        icon="i-lucide-triangle-alert"
        :title="`${preview.blocked_total} dari ${preview.companies_total} company pemakai ${gated ? 'tidak punya akses' : 'akan kehilangan akses'}`"
      />
      <ul class="max-h-56 space-y-1 overflow-y-auto text-sm">
        <li v-for="c in preview.blocked" :key="c.id" class="flex flex-wrap items-center justify-between gap-2">
          <NuxtLink :to="`/companies/${c.id}/subscriptions/${solution.id}`" class="font-medium text-highlighted hover:underline">{{ c.name }}</NuxtLink>
          <span class="text-xs text-muted">
            {{ c.role_users }} user punya role · {{ c.sessions }} sesi aktif<template v-if="c.ever_subscribed"> · pernah berlangganan</template>
          </span>
        </li>
      </ul>
      <p v-if="preview.blocked_total > preview.blocked.length" class="text-xs text-muted">
        Menampilkan {{ preview.blocked.length }} dari {{ preview.blocked_total }} company.
      </p>
      <UButton color="neutral" variant="outline" icon="i-lucide-user-plus" @click="openEnroll">Daftarkan company</UButton>
    </div>
    <p v-else-if="preview" class="text-sm text-muted">
      {{ preview.companies_total }} company memakai solution ini; tidak ada yang {{ gated ? 'tertahan' : 'akan kehilangan akses' }}.
    </p>

    <UModal
      v-model:open="enrollOpen"
      title="Daftarkan company"
      description="Company pemakai yang belum pernah berlangganan dipasangi plan ini, tanpa trial."
    >
      <template #body>
        <div class="space-y-4">
          <UFormField label="Plan">
            <USelect v-model="planId" :items="plans.map(p => ({ label: p.name, value: p.id }))" class="w-full" />
          </UFormField>
          <USkeleton v-if="!report" class="h-16 w-full" />
          <template v-else>
            <p class="text-sm">{{ report.enrolled }} company akan didaftarkan.</p>
            <ul class="max-h-56 space-y-1 overflow-y-auto text-sm text-muted">
              <li v-for="c in report.companies" :key="c.id">{{ c.name }}</li>
            </ul>
          </template>
          <div class="flex justify-end gap-2">
            <UButton color="neutral" variant="ghost" @click="enrollOpen = false">Batal</UButton>
            <UButton :disabled="!report?.enrolled" :loading="enrolling" @click="runEnroll">Daftarkan</UButton>
          </div>
        </div>
      </template>
    </UModal>
  </div>
</template>
