<script setup lang="ts">
import type { PlanResponse, SubscriptionResponse, UsageItemResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const { t } = useI18n()
const route = useRoute()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const id = computed(() => String(route.params.subscriptionId ?? ''))
const base = computed(() => `/api/v1/subscriptions/${id.value}`)
const sub = ref<SubscriptionResponse | null>(null)
const usage = ref<UsageItemResponse[]>([])
const error = ref('')
const busy = ref(false)
const live = computed(() => !!sub.value && ['trialing', 'active', 'past_due'].includes(sub.value.status))

async function load() {
  error.value = ''
  try {
    const s = (await api.get<SubscriptionResponse>(base.value)).data
    sub.value = s
    usage.value = (await api.get<UsageItemResponse[]>(`/api/v1/companies/${s.company_id}/solutions/${s.solution_id}/usage`)).data
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.adminSubscription.loadFailed')
  }
}
watch(id, load, { immediate: true })

async function act(fn: () => Promise<unknown>, done: string) {
  busy.value = true
  try {
    await fn()
    toast.add({ title: done, color: 'success' })
    await load()
    return true
  } catch (err) {
    toastError(err)
    return false
  } finally {
    busy.value = false
  }
}

// ── Ganti plan ──
const planOpen = ref(false)
const plans = ref<PlanResponse[]>([])
const change = reactive({ plan_id: '', cycle: '', effective: 'auto' })
const cycles = computed(() => (plans.value.find(p => p.id === change.plan_id)?.cycles ?? []).filter(c => c.is_active))
watch(() => change.plan_id, () => { change.cycle = cycles.value[0]?.code ?? '' })
const effectiveItems = computed(() => [
  { label: t('page.adminSubscription.changeModal.effectiveAuto'), value: 'auto', description: t('page.adminSubscription.changeModal.effectiveAutoHelp') },
  { label: t('page.adminSubscription.changeModal.effectiveNow'), value: 'now' }, { label: t('page.adminSubscription.changeModal.effectivePeriodEnd'), value: 'period_end' },
])

async function openChange() {
  try {
    plans.value = await fetchAll<PlanResponse>(`/api/v1/solutions/${sub.value!.solution_id}/plans`, { is_active: true })
    Object.assign(change, { plan_id: '', cycle: '', effective: 'auto' })
    planOpen.value = true
  } catch (err) {
    toastError(err, t('page.adminSubscription.toast.plansFailed'))
  }
}

async function submitChange(force = false) {
  busy.value = true
  try {
    await api.post(`${base.value}/change-plan`, {
      plan_id: change.plan_id, cycle: change.cycle, effective: change.effective === 'auto' ? undefined : change.effective, force,
    })
    planOpen.value = false
    toast.add({ title: t('page.adminSubscription.toast.planChanged'), color: 'success' })
    await load()
  } catch (err) {
    const items = usageExceedsOf(err)
    if (!force && items.length) {
      const ok = await confirm({
        title: t('page.adminSubscription.confirmUsage.title'),
        description: t('page.adminSubscription.confirmUsage.description', { usage: usageExceedsText(items) }),
        confirmLabel: t('page.adminSubscription.confirmUsage.confirm'),
        danger: true,
      })
      if (ok) await submitChange(true)
    } else {
      toastError(err, t('page.adminSubscription.toast.planChangeFailed'))
    }
  } finally {
    busy.value = false
  }
}

// ── Ketentuan ──
const terms = reactive({ auto_renew: true, end: '', custom_price: '', note: '' })
watch(sub, (s) => {
  if (s) Object.assign(terms, { auto_renew: s.auto_renew, end: '', custom_price: s.custom_price ?? '', note: s.note ?? '' })
})
const priceError = computed(() => terms.custom_price && !/^\d{1,16}(\.\d{1,2})?$/.test(terms.custom_price) ? t('page.adminSubscription.terms.priceInvalid') : undefined)

async function saveTerms() {
  const s = sub.value!
  const body: Record<string, unknown> = {}
  if (terms.auto_renew !== s.auto_renew) body.auto_renew = terms.auto_renew
  if (terms.end) body[s.status === 'trialing' ? 'trial_ends_at' : 'current_period_end'] = new Date(`${terms.end}T00:00:00`).toISOString()
  if (terms.custom_price !== (s.custom_price ?? '')) body.custom_price = terms.custom_price || null
  if (terms.note.trim() !== (s.note ?? '')) body.note = terms.note.trim()
  if (Object.keys(body).length) await act(() => api.patch(base.value, body), t('page.adminSubscription.toast.termsSaved'))
}

async function cancel(atPeriodEnd: boolean) {
  const s = sub.value!
  const ok = await confirm({
    title: atPeriodEnd ? t('page.adminSubscription.cancel.confirmPeriodEndTitle') : t('page.adminSubscription.cancel.confirmNowTitle'),
    description: atPeriodEnd ? t('page.adminSubscription.cancel.confirmPeriodEndDescription', { date: formatDate(s.current_period_end) }) : t('page.adminSubscription.cancel.confirmNowDescription'),
    confirmLabel: t('page.adminSubscription.cancel.confirm'),
    danger: true,
    typeToConfirm: atPeriodEnd ? undefined : s.plan_code,
  })
  if (ok) act(() => api.post(`${base.value}/cancel`, { at_period_end: atPeriodEnd }), atPeriodEnd ? t('page.adminSubscription.toast.cancelScheduled') : t('page.adminSubscription.toast.canceled'))
}

const visibleUsage = computed(() => usage.value.filter(u => u.granted || Number(u.used) > 0))
</script>

<template>
  <AppPage
    :title="sub?.company_name ?? t('page.adminSubscription.fallbackTitle')"
    :breadcrumbs="[{ label: t('nav.subscriptions'), icon: 'i-lucide-package', to: '/admin/subscriptions' }, { label: sub?.company_name ?? '…' }]"
    narrow
  >
    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <USkeleton v-else-if="!sub" class="h-48 w-full" />
    <template v-else>
      <SectionCard :title="sub.solution_name">
        <template v-if="live" #actions>
          <UButton size="sm" :disabled="busy" @click="openChange">{{ t('page.adminSubscription.changePlan') }}</UButton>
          <UButton
            v-if="sub.cancel_at_period_end || sub.status === 'past_due'"
            size="sm"
            variant="outline"
            :loading="busy"
            @click="act(() => api.post(`${base}/reactivate`), t('page.adminSubscription.toast.reactivated'))"
          >
            {{ t('page.adminSubscription.reactivate') }}
          </UButton>
        </template>
        <dl class="grid gap-4 text-sm sm:grid-cols-3">
          <div><dt class="text-muted">{{ t('page.adminSubscription.fields.plan') }}</dt><dd class="mt-1 font-medium text-highlighted">{{ sub.plan_name }}</dd></div>
          <div><dt class="text-muted">{{ t('common.status') }}</dt><dd class="mt-1"><StatusBadge :status="sub.status" /></dd></div>
          <div><dt class="text-muted">{{ t('page.adminSubscription.fields.price') }}</dt><dd class="mt-1">{{ formatPrice(sub.price_at_purchase, sub.currency) }}<template v-if="sub.custom_price"> {{ t('page.adminSubscription.fields.customSuffix') }}</template></dd></div>
          <div><dt class="text-muted">{{ t('page.adminSubscription.fields.cycle') }}</dt><dd class="mt-1 font-mono text-xs">{{ sub.billing_cycle }}</dd></div>
          <div><dt class="text-muted">{{ t('page.adminSubscription.fields.period') }}</dt><dd class="mt-1">{{ formatDate(sub.current_period_start) }} – {{ formatDate(sub.current_period_end) }}</dd></div>
          <div v-if="sub.trial_ends_at"><dt class="text-muted">{{ t('page.adminSubscription.fields.trialEnd') }}</dt><dd class="mt-1">{{ formatDate(sub.trial_ends_at) }}</dd></div>
          <div v-if="sub.canceled_at"><dt class="text-muted">{{ t('page.adminSubscription.fields.stopped') }}</dt><dd class="mt-1">{{ formatDate(sub.canceled_at) }}</dd></div>
        </dl>
        <UAlert v-if="sub.paused_at" color="warning" variant="subtle" icon="i-lucide-pause" :title="t('page.adminSubscription.paused')" />
        <UAlert v-if="sub.cancel_at_period_end" color="warning" variant="subtle" :title="t('page.adminSubscription.stopsOn', { date: formatDate(sub.current_period_end) })" />
        <UAlert
          v-if="sub.scheduled_change"
          color="info"
          variant="subtle"
          :title="t('page.adminSubscription.scheduledChange', { plan: sub.scheduled_change.plan_name, date: formatDate(sub.scheduled_change.effective_at) })"
          :actions="[{ label: t('page.adminSubscription.cancelChange'), color: 'neutral', variant: 'outline', disabled: busy, onClick: () => { act(() => api.post(`${base}/scheduled-change/cancel`), t('page.adminSubscription.toast.changeCanceled')) } }]"
        />
      </SectionCard>

      <SectionCard v-if="visibleUsage.length" :title="t('page.adminSubscription.usage')">
        <UsageList :items="visibleUsage" />
      </SectionCard>

      <SubscriptionAddonsCard :subscription="sub" :live="live" @changed="load" />
      <OverrideCard :company-id="sub.company_id" :solution-id="sub.solution_id" @changed="load" />

      <SectionCard v-if="live" :title="t('page.adminSubscription.terms.title')">
        <form class="space-y-4" @submit.prevent="saveTerms">
          <USwitch v-model="terms.auto_renew" :label="t('page.adminSubscription.terms.autoRenew')" :description="t('page.adminSubscription.terms.autoRenewHelp')" />
          <div class="grid gap-4 sm:grid-cols-2">
            <UFormField :label="sub.status === 'trialing' ? t('page.adminSubscription.terms.newTrialEnd') : t('page.adminSubscription.terms.newPeriodEnd')" :help="t('page.adminSubscription.terms.emptyUnchanged')">
              <UInput v-model="terms.end" type="date" class="w-full" />
            </UFormField>
            <UFormField :label="t('page.adminSubscription.terms.customPrice')" :help="t('page.adminSubscription.terms.customPriceHelp')" :error="priceError">
              <UInput v-model="terms.custom_price" inputmode="decimal" class="w-full" />
            </UFormField>
          </div>
          <UFormField :label="t('page.adminSubscription.terms.note')" :help="t('page.adminSubscription.terms.noteHelp')">
            <UTextarea v-model="terms.note" :rows="2" maxlength="2000" class="w-full" />
          </UFormField>
          <UButton type="submit" :loading="busy" :disabled="!!priceError">{{ t('page.adminSubscription.terms.submit') }}</UButton>
        </form>
      </SectionCard>

      <SectionCard v-if="live" :title="t('page.adminSubscription.cancel.title')" :description="t('page.adminSubscription.cancel.description')">
        <template #actions>
          <UButton v-if="!sub.cancel_at_period_end && sub.status !== 'past_due'" size="sm" color="neutral" variant="outline" :disabled="busy" @click="cancel(true)">{{ t('page.adminSubscription.cancel.atPeriodEnd') }}</UButton>
          <UButton size="sm" color="error" variant="outline" :disabled="busy" @click="cancel(false)">{{ t('page.adminSubscription.cancel.now') }}</UButton>
        </template>
      </SectionCard>
    </template>

    <UModal v-model:open="planOpen" :title="t('page.adminSubscription.changePlan')">
      <template #body>
        <form class="space-y-4" @submit.prevent="submitChange()">
          <UFormField :label="t('page.adminSubscription.changeModal.plan')">
            <USelect v-model="change.plan_id" :items="plans.map(p => ({ label: p.is_public ? p.name : t('page.adminSubscription.changeModal.nonPublic', { name: p.name }), value: p.id }))" :placeholder="t('page.adminSubscription.changeModal.planPlaceholder')" class="w-full" />
          </UFormField>
          <UFormField :label="t('page.adminSubscription.changeModal.cycle')">
            <USelect v-model="change.cycle" :items="cycles.map(c => ({ label: cycleLabel(c.months), value: c.code }))" :disabled="!cycles.length" class="w-full" />
          </UFormField>
          <UFormField :label="t('page.adminSubscription.changeModal.effective')">
            <URadioGroup v-model="change.effective" :items="effectiveItems" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="planOpen = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="busy" :disabled="!change.plan_id">{{ t('page.adminSubscription.changePlan') }}</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </AppPage>
</template>
