<script setup lang="ts">
import type { CompanyPlanResponse, CompanySubscriptionResponse, PlanRequestResponse, SolutionResponse, UsageItemResponse } from '~/types/api'

const route = useRoute()
const ctx = useCompanyContext()
const perms = useCompanyPermissions()
const auth = useAuthStore()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()
const { load: loadApps } = useApps()

const solutionId = computed(() => String(route.params.solutionId ?? ''))
const base = computed(() => `/api/v1/companies/${ctx.companyId.value}/solutions/${solutionId.value}`)

const solution = ref<SolutionResponse | null>(null)
const state = ref<CompanySubscriptionResponse | null>(null)
const plans = ref<CompanyPlanResponse[]>([])
const usage = ref<UsageItemResponse[]>([])
const requests = ref<PlanRequestResponse[]>([])
const error = ref('')
const busy = ref(false)

const sub = computed(() => state.value?.subscription ?? null)
const canManage = computed(() => perms.can('subscription.manage'))
const visibleUsage = computed(() => usage.value.filter(u => u.granted || Number(u.used) > 0))
// Benefit jumlah cabang yang ditegakkan: aplikasi hanya memakai cabang yang diaktifkan.
const branchUsage = computed(() => usage.value.find(u => u.usage_source === 'platform.branches' && u.enforcement === 'hard') ?? null)

async function load() {
  if (!ctx.canAccess.value) return
  error.value = ''
  try {
    const [so, st, pl, us, rq] = await Promise.all([
      api.get<SolutionResponse>(`/api/v1/solutions/${solutionId.value}`),
      api.get<CompanySubscriptionResponse>(`${base.value}/subscription`),
      api.get<CompanyPlanResponse[]>(`${base.value}/plans`),
      api.get<UsageItemResponse[]>(`${base.value}/usage`),
      api.get<PlanRequestResponse[]>(`${base.value}/plan-requests`, { query: { limit: 10 } }),
    ])
    solution.value = so.data
    state.value = st.data
    plans.value = pl.data
    usage.value = us.data
    requests.value = rq.data
  } catch (err) {
    error.value = (err as { message?: string }).message || 'Gagal memuat langganan'
  }
}
watch([base, ctx.canAccess], load, { immediate: true })

async function run(path: string, body: unknown, done: string) {
  busy.value = true
  try {
    await api.post(path.startsWith('/') ? path : `${base.value}/${path}`, body)
    toast.add({ title: done, color: 'success' })
    loadApps(true)
    return true
  } catch (err) {
    const items = usageExceedsOf(err)
    if (items.length) toast.add({ title: 'Pemakaian melebihi batas plan', description: usageExceedsText(items), color: 'error' })
    else toastError(err)
    return false
  } finally {
    busy.value = false
    await load()
  }
}

// ── Pilih plan ──
const picked = ref<CompanyPlanResponse | null>(null)
const pickOpen = computed({ get: () => !!picked.value, set: (v) => { if (!v) picked.value = null } })
const form = reactive({ cycle: '', note: '' })

function pick(p: CompanyPlanResponse) {
  Object.assign(form, { cycle: p.cycles[0]?.code ?? '', note: '' })
  picked.value = p
}

const cycleItems = computed(() => (picked.value?.cycles ?? []).map(c => ({
  label: picked.value!.price_model === 'custom' ? cycleLabel(c.months) : `${formatPrice(c.price, picked.value!.currency)} ${cycleLabel(c.months)}`,
  value: c.code,
})))

const consequence = computed(() => {
  const p = picked.value
  if (!p) return ''
  if (p.action === 'request') return 'Pengajuan dikirim ke platform. Plan baru berlaku setelah disetujui.'
  if (p.action === 'subscribe') return p.trial_available ? `Dimulai dengan uji coba ${p.trial_days} hari, lalu plan ini aktif.` : 'Langganan langsung aktif.'
  if (sub.value?.status === 'trialing') return `Plan langsung berlaku. Uji coba tetap berakhir ${formatDate(sub.value.trial_ends_at)}.`
  return p.effective === 'period_end'
    ? `Sebagian hak berkurang, jadi plan ini mulai berlaku ${formatDate(sub.value?.current_period_end)}.`
    : 'Plan langsung berlaku dan periode baru dimulai hari ini.'
})

async function submit() {
  const p = picked.value!
  const body = { plan_id: p.id, cycle: form.cycle }
  const ok = p.action === 'request'
    ? await run('plan-requests', { ...body, note: form.note.trim() || null }, 'Pengajuan dikirim')
    : p.action === 'subscribe'
      ? await run('subscribe', body, 'Langganan aktif')
      : await run('subscription/change-plan', body, p.effective === 'period_end' ? 'Perubahan plan dijadwalkan' : 'Plan diganti')
  if (ok) picked.value = null
}

const actionLabel = (p: CompanyPlanResponse) =>
  ({ subscribe: p.trial_available ? 'Mulai uji coba' : 'Pilih plan', change: 'Ganti ke plan ini', request: 'Ajukan plan', current: '', unavailable: '' })[p.action]

async function cancel() {
  const ok = await confirm({
    title: 'Berhenti berlangganan?',
    description: `Langganan tetap dapat dipakai sampai ${formatDate(sub.value?.current_period_end)} dan dapat dilanjutkan sebelum itu.`,
    confirmLabel: 'Berhenti berlangganan',
    danger: true,
  })
  if (ok) run('subscription/cancel', undefined, 'Pembatalan dijadwalkan')
}

async function withdraw() {
  const ok = await confirm({ title: 'Tarik pengajuan?', description: 'Plan dapat diajukan lagi kapan saja.', confirmLabel: 'Tarik pengajuan' })
  if (ok) run(`/api/v1/plan-requests/${state.value!.pending_request!.id}/cancel`, undefined, 'Pengajuan ditarik')
}

const decided = computed(() => requests.value.filter(r => r.status !== 'pending'))

// ── Aksi platform admin ──
// Plan non-publik, harga khusus, dan tanggal periode hanya diatur platform admin lewat endpoint admin.
const showAssign = ref(false)
const adminActions = computed(() => sub.value
  ? [{ label: 'Kelola langganan', icon: 'i-lucide-settings', color: 'neutral' as const, variant: 'outline' as const, to: `/admin/subscriptions/${sub.value.id}` }]
  : [{ label: 'Pasang langganan', icon: 'i-lucide-plus', color: 'neutral' as const, variant: 'outline' as const, onClick: () => { showAssign.value = true } }])
</script>

<template>
  <CompanyPage
    :title="solution?.name ?? 'Langganan'"
    :section="{ label: 'Langganan', to: `/companies/${ctx.companyId.value}/subscriptions` }"
    :trail="[{ label: solution?.name ?? '…' }]"
  >
    <UAlert v-if="error" color="error" variant="subtle" :title="error" :actions="[{ label: 'Coba lagi', color: 'neutral', variant: 'outline', onClick: load }]" />
    <USkeleton v-else-if="!state" class="h-48 w-full" />
    <template v-else>
      <UAlert
        v-if="auth.isPlatformAdmin"
        color="neutral"
        variant="subtle"
        icon="i-lucide-shield"
        title="Aksi platform admin"
        :description="sub
          ? 'Ganti ke plan mana pun (termasuk non-publik), ubah periode, harga khusus, dan add-on dari halaman admin.'
          : 'Pasang langganan dengan plan mana pun, termasuk plan non-publik yang tidak tampil di pilihan plan.'"
        :actions="adminActions"
      />
      <UAlert
        v-if="state.pending_request"
        color="info"
        variant="subtle"
        icon="i-lucide-clock"
        :title="`Menunggu persetujuan plan ${state.pending_request.plan_name}`"
        :description="`Diajukan ${state.pending_request.requested_by_name}, ${formatDate(state.pending_request.created_at)}.`"
        :actions="canManage ? [{ label: 'Tarik pengajuan', color: 'neutral', variant: 'outline', disabled: busy, onClick: withdraw }] : []"
      />

      <SectionCard title="Plan saat ini">
        <template v-if="sub && canManage" #actions>
          <UButton v-if="sub.cancel_at_period_end" :loading="busy" @click="run('subscription/resume', undefined, 'Langganan dilanjutkan')">Lanjutkan langganan</UButton>
          <UButton v-else-if="sub.status !== 'past_due'" color="neutral" variant="outline" :disabled="busy" @click="cancel">Berhenti berlangganan</UButton>
        </template>
        <p v-if="!sub" class="text-sm text-muted">Company ini belum berlangganan.</p>
        <template v-else>
          <dl class="grid gap-4 text-sm sm:grid-cols-3">
            <div>
              <dt class="text-muted">Plan</dt>
              <dd class="mt-1 font-medium text-highlighted">{{ sub.plan_name }}</dd>
            </div>
            <div>
              <dt class="text-muted">Status</dt>
              <dd class="mt-1"><StatusBadge :status="sub.status" /></dd>
            </div>
            <div>
              <dt class="text-muted">{{ sub.status === 'trialing' ? 'Uji coba berakhir' : sub.cancel_at_period_end ? 'Berhenti' : sub.auto_renew ? 'Diperpanjang' : 'Berakhir' }}</dt>
              <dd class="mt-1">{{ formatDate(sub.current_period_end) }}</dd>
            </div>
          </dl>
          <UAlert
            v-if="sub.scheduled_change"
            color="info"
            variant="subtle"
            icon="i-lucide-calendar-clock"
            :title="`Berganti ke ${sub.scheduled_change.plan_name} pada ${formatDate(sub.scheduled_change.effective_at)}`"
            :actions="canManage ? [{ label: 'Batalkan perubahan', color: 'neutral', variant: 'outline', disabled: busy, onClick: () => { run('subscription/scheduled-change/cancel', undefined, 'Perubahan plan dibatalkan') } }] : []"
          />
          <UAlert
            v-if="sub.status === 'past_due'"
            color="warning"
            variant="subtle"
            icon="i-lucide-triangle-alert"
            title="Masa langganan sudah berakhir"
            description="Hubungi platform untuk memperpanjang."
          />
        </template>
      </SectionCard>

      <SectionCard v-if="visibleUsage.length" title="Pemakaian">
        <UsageList :items="visibleUsage" />
      </SectionCard>

      <SolutionBranchesCard
        v-if="branchUsage && solution?.access_mode === 'subscription'"
        :company-id="ctx.companyId.value"
        :solution-id="solutionId"
        :usage="branchUsage"
        @changed="load"
      />

      <SectionCard title="Pilihan plan" :description="canManage ? undefined : 'Kamu tidak punya izin mengelola langganan.'">
        <UEmpty v-if="!plans.length" icon="i-lucide-package" title="Belum ada plan" variant="naked" />
        <div v-else class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <div
            v-for="p in plans"
            :key="p.id"
            class="flex flex-col gap-3 rounded-lg border p-4"
            :class="p.action === 'current' ? 'border-primary' : 'border-default'"
          >
            <div>
              <div class="flex items-center justify-between gap-2">
                <h3 class="font-semibold text-highlighted">{{ p.name }}</h3>
                <UBadge v-if="p.action === 'current'" variant="subtle">Dipakai</UBadge>
                <UBadge v-else-if="p.is_featured" color="neutral" variant="outline">Unggulan</UBadge>
              </div>
              <p v-if="p.description" class="mt-1 text-sm text-muted">{{ p.description }}</p>
            </div>
            <p class="text-sm">
              <template v-if="p.price_model === 'custom'">Harga lewat kesepakatan</template>
              <template v-else>
                <span v-for="c in p.cycles" :key="c.id" class="block">
                  {{ formatPrice(c.price, p.currency) }} {{ cycleLabel(c.months) }}{{ p.price_model === 'per_unit' ? ' per unit' : '' }}
                </span>
              </template>
            </p>
            <ul class="flex-1 space-y-1 text-sm">
              <li v-for="b in p.benefits" :key="b.benefit_id" class="flex justify-between gap-3">
                <span class="text-muted">{{ b.name }}</span>
                <span class="text-right text-highlighted">{{ benefitValueLabel(b.value, b) }}</span>
              </li>
            </ul>
            <p v-if="p.exceeds.length" class="text-xs text-warning">Pemakaian tidak muat. {{ usageExceedsText(p.exceeds) }}</p>
            <UButton
              v-if="canManage && actionLabel(p)"
              block
              :variant="p.action === 'request' ? 'outline' : 'solid'"
              :disabled="busy || (p.action === 'request' && !!state.pending_request)"
              @click="pick(p)"
            >
              {{ actionLabel(p) }}
            </UButton>
          </div>
        </div>
      </SectionCard>

      <SectionCard v-if="decided.length" title="Riwayat pengajuan">
        <ul class="divide-y divide-default text-sm">
          <li v-for="r in decided" :key="r.id" class="flex flex-wrap items-center justify-between gap-2 py-2">
            <div class="min-w-0">
              <p class="text-highlighted">{{ r.plan_name }}</p>
              <p class="text-muted">{{ formatDate(r.created_at) }}<template v-if="r.decision_note"> · {{ r.decision_note }}</template></p>
            </div>
            <StatusBadge :status="r.status" />
          </li>
        </ul>
      </SectionCard>
    </template>

    <SubscriptionCreateModal
      v-if="auth.isPlatformAdmin"
      v-model:open="showAssign"
      :company="ctx.company.value ? { id: ctx.company.value.id, name: ctx.company.value.name } : null"
      :solution-id="solutionId"
      @created="() => { toast.add({ title: 'Langganan dipasang', color: 'success' }); loadApps(true); load() }"
    />

    <UModal v-model:open="pickOpen" :title="picked ? (picked.action === 'request' ? `Ajukan ${picked.name}` : picked.name) : ''" :description="consequence">
      <template #body>
        <form v-if="picked" class="space-y-4" @submit.prevent="submit">
          <UFormField label="Siklus">
            <URadioGroup v-model="form.cycle" :items="cycleItems" />
          </UFormField>
          <UFormField v-if="picked.action === 'request'" label="Catatan untuk platform">
            <UTextarea v-model="form.note" :rows="3" maxlength="1000" placeholder="Opsional" class="w-full" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="pickOpen = false">Batal</UButton>
            <UButton type="submit" :loading="busy">{{ actionLabel(picked) }}</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </CompanyPage>
</template>
