<script setup lang="ts">
import type { CompanyPlanResponse, CompanySubscriptionResponse, PlanRequestResponse, SolutionResponse, UsageItemResponse } from '~/types/api'

const route = useRoute()
const { t } = useI18n()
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
    error.value = (err as { message?: string }).message || t('page.companySubscription.loadFailed')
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
    if (items.length) toast.add({ title: t('page.companySubscription.toast.usageExceeds'), description: usageExceedsText(items), color: 'error' })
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
  label: picked.value!.price_model === 'custom' ? cycleLabel(c.months) : t('page.companySubscription.priceCycle', { price: formatPrice(c.price, picked.value!.currency), cycle: cycleLabel(c.months) }),
  value: c.code,
})))

const consequence = computed(() => {
  const p = picked.value
  if (!p) return ''
  if (p.action === 'request') return t('page.companySubscription.consequence.request')
  if (p.action === 'subscribe') return p.trial_available ? t('page.companySubscription.consequence.subscribeTrial', { days: p.trial_days }, p.trial_days) : t('page.companySubscription.consequence.subscribe')
  if (sub.value?.status === 'trialing') return t('page.companySubscription.consequence.changeTrialing', { date: formatDate(sub.value.trial_ends_at) })
  return p.effective === 'period_end'
    ? t('page.companySubscription.consequence.changePeriodEnd', { date: formatDate(sub.value?.current_period_end) })
    : t('page.companySubscription.consequence.changeNow')
})

async function submit() {
  const p = picked.value!
  const body = { plan_id: p.id, cycle: form.cycle }
  const ok = p.action === 'request'
    ? await run('plan-requests', { ...body, note: form.note.trim() || null }, t('page.companySubscription.toast.requestSent'))
    : p.action === 'subscribe'
      ? await run('subscribe', body, t('page.companySubscription.toast.subscribed'))
      : await run('subscription/change-plan', body, p.effective === 'period_end' ? t('page.companySubscription.toast.changeScheduled') : t('page.companySubscription.toast.planChanged'))
  if (ok) picked.value = null
}

const actionLabel = (p: CompanyPlanResponse) =>
  ({ subscribe: p.trial_available ? t('page.companySubscription.action.startTrial') : t('page.companySubscription.action.choosePlan'), change: t('page.companySubscription.action.switchPlan'), request: t('page.companySubscription.action.requestPlan'), current: '', unavailable: '' })[p.action]

async function cancel() {
  const ok = await confirm({
    title: t('page.companySubscription.confirm.cancelTitle'),
    description: t('page.companySubscription.confirm.cancelDescription', { date: formatDate(sub.value?.current_period_end) }),
    confirmLabel: t('page.companySubscription.cancel'),
    danger: true,
  })
  if (ok) run('subscription/cancel', undefined, t('page.companySubscription.toast.cancelScheduled'))
}

async function withdraw() {
  const ok = await confirm({ title: t('page.companySubscription.confirm.withdrawTitle'), description: t('page.companySubscription.confirm.withdrawDescription'), confirmLabel: t('page.companySubscription.withdraw') })
  if (ok) run(`/api/v1/plan-requests/${state.value!.pending_request!.id}/cancel`, undefined, t('page.companySubscription.toast.withdrawn'))
}

const decided = computed(() => requests.value.filter(r => r.status !== 'pending'))

// ── Aksi platform admin ──
// Plan non-publik, harga khusus, dan tanggal periode hanya diatur platform admin lewat endpoint admin.
const showAssign = ref(false)
const adminActions = computed(() => sub.value
  ? [{ label: t('page.companySubscription.admin.manage'), icon: 'i-lucide-settings', color: 'neutral' as const, variant: 'outline' as const, to: `/admin/subscriptions/${sub.value.id}` }]
  : [{ label: t('page.companySubscription.admin.assign'), icon: 'i-lucide-plus', color: 'neutral' as const, variant: 'outline' as const, onClick: () => { showAssign.value = true } }])
</script>

<template>
  <CompanyPage
    :title="solution?.name ?? t('nav.subscriptions')"
    :section="{ label: t('nav.subscriptions'), to: `/companies/${ctx.companyId.value}/subscriptions` }"
    :trail="[{ label: solution?.name ?? '…' }]"
  >
    <SolutionTabs
      :model-value="solutionId"
      :to="id => `/companies/${ctx.companyId.value}/subscriptions/${id}`"
      exclude-console
      active-only
    />
    <UAlert v-if="error" color="error" variant="subtle" :title="error" :actions="[{ label: t('common.retry'), color: 'neutral', variant: 'outline', onClick: load }]" />
    <USkeleton v-else-if="!state" class="h-48 w-full" />
    <template v-else>
      <UAlert
        v-if="auth.isPlatformAdmin"
        color="neutral"
        variant="subtle"
        icon="i-lucide-shield"
        :title="t('page.companySubscription.admin.title')"
        :description="sub
          ? t('page.companySubscription.admin.manageHint')
          : t('page.companySubscription.admin.assignHint')"
        :actions="adminActions"
      />
      <UAlert
        v-if="state.pending_request"
        color="info"
        variant="subtle"
        icon="i-lucide-clock"
        :title="t('page.companySubscription.pending.title', { plan: state.pending_request.plan_name })"
        :description="t('page.companySubscription.pending.description', { name: state.pending_request.requested_by_name, date: formatDate(state.pending_request.created_at) })"
        :actions="canManage ? [{ label: t('page.companySubscription.withdraw'), color: 'neutral', variant: 'outline', disabled: busy, onClick: withdraw }] : []"
      />

      <SectionCard :title="t('page.companySubscription.current.title')">
        <template v-if="sub && canManage" #actions>
          <UButton v-if="sub.cancel_at_period_end" :loading="busy" @click="run('subscription/resume', undefined, t('page.companySubscription.toast.resumed'))">{{ t('page.companySubscription.resume') }}</UButton>
          <UButton v-else-if="sub.status !== 'past_due'" color="neutral" variant="outline" :disabled="busy" @click="cancel">{{ t('page.companySubscription.cancel') }}</UButton>
        </template>
        <p v-if="!sub" class="text-sm text-muted">{{ t('page.companySubscription.current.none') }}</p>
        <template v-else>
          <dl class="grid gap-4 text-sm sm:grid-cols-3">
            <div>
              <dt class="text-muted">{{ t('page.companySubscription.current.plan') }}</dt>
              <dd class="mt-1 font-medium text-highlighted">{{ sub.plan_name }}</dd>
            </div>
            <div>
              <dt class="text-muted">{{ t('common.status') }}</dt>
              <dd class="mt-1"><StatusBadge :status="sub.status" /></dd>
            </div>
            <div>
              <dt class="text-muted">{{ sub.status === 'trialing' ? t('page.companySubscription.current.trialEnds') : sub.cancel_at_period_end ? t('page.companySubscription.current.stops') : sub.auto_renew ? t('page.companySubscription.current.renews') : t('page.companySubscription.current.ends') }}</dt>
              <dd class="mt-1">{{ formatDate(sub.current_period_end) }}</dd>
            </div>
          </dl>
          <UAlert
            v-if="sub.scheduled_change"
            color="info"
            variant="subtle"
            icon="i-lucide-calendar-clock"
            :title="t('page.companySubscription.scheduled.title', { plan: sub.scheduled_change.plan_name, date: formatDate(sub.scheduled_change.effective_at) })"
            :actions="canManage ? [{ label: t('page.companySubscription.scheduled.cancel'), color: 'neutral', variant: 'outline', disabled: busy, onClick: () => { run('subscription/scheduled-change/cancel', undefined, t('page.companySubscription.toast.changeCanceled')) } }] : []"
          />
          <UAlert
            v-if="sub.status === 'past_due'"
            color="warning"
            variant="subtle"
            icon="i-lucide-triangle-alert"
            :title="t('page.companySubscription.pastDue.title')"
            :description="t('page.companySubscription.pastDue.description')"
          />
        </template>
      </SectionCard>

      <SectionCard v-if="visibleUsage.length" :title="t('page.companySubscription.usage')">
        <UsageList :items="visibleUsage" />
      </SectionCard>

      <SolutionBranchesCard
        v-if="branchUsage && solution?.access_mode === 'subscription'"
        :company-id="ctx.companyId.value"
        :solution-id="solutionId"
        :usage="branchUsage"
        @changed="load"
      />

      <SectionCard :title="t('page.companySubscription.plans.title')" :description="canManage ? undefined : t('page.companySubscription.plans.noPermission')">
        <UEmpty v-if="!plans.length" icon="i-lucide-package" :title="t('page.companySubscription.plans.empty')" variant="naked" />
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
                <UBadge v-if="p.action === 'current'" variant="subtle">{{ t('page.companySubscription.plans.current') }}</UBadge>
                <UBadge v-else-if="p.is_featured" color="neutral" variant="outline">{{ t('page.companySubscription.plans.featured') }}</UBadge>
              </div>
              <p v-if="p.description" class="mt-1 text-sm text-muted">{{ p.description }}</p>
            </div>
            <p class="text-sm">
              <template v-if="p.price_model === 'custom'">{{ t('page.companySubscription.plans.customPrice') }}</template>
              <template v-else>
                <span v-for="c in p.cycles" :key="c.id" class="block">
                  {{ t(p.price_model === 'per_unit' ? 'page.companySubscription.priceCyclePerUnit' : 'page.companySubscription.priceCycle', { price: formatPrice(c.price, p.currency), cycle: cycleLabel(c.months) }) }}
                </span>
              </template>
            </p>
            <ul class="flex-1 space-y-1 text-sm">
              <li v-for="b in p.benefits" :key="b.benefit_id" class="flex justify-between gap-3">
                <span class="text-muted">{{ b.name }}</span>
                <span class="text-right text-highlighted">{{ benefitValueLabel(b.value, b) }}</span>
              </li>
            </ul>
            <p v-if="p.exceeds.length" class="text-xs text-warning">{{ t('page.companySubscription.plans.exceeds', { details: usageExceedsText(p.exceeds) }) }}</p>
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

      <SectionCard v-if="decided.length" :title="t('page.companySubscription.history')">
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
      @created="() => { toast.add({ title: t('page.companySubscription.toast.assigned'), color: 'success' }); loadApps(true); load() }"
    />

    <UModal v-model:open="pickOpen" :title="picked ? (picked.action === 'request' ? t('page.companySubscription.pick.requestTitle', { plan: picked.name }) : picked.name) : ''" :description="consequence">
      <template #body>
        <form v-if="picked" class="space-y-4" @submit.prevent="submit">
          <UFormField :label="t('page.companySubscription.pick.cycle')">
            <URadioGroup v-model="form.cycle" :items="cycleItems" />
          </UFormField>
          <UFormField v-if="picked.action === 'request'" :label="t('page.companySubscription.pick.note')">
            <UTextarea v-model="form.note" :rows="3" maxlength="1000" :placeholder="t('page.companySubscription.pick.optional')" class="w-full" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="pickOpen = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="busy">{{ actionLabel(picked) }}</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </CompanyPage>
</template>
