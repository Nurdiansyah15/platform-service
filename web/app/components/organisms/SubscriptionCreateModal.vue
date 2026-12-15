<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { CompanyResponse, PlanResponse, SolutionResponse, SubscriptionResponse } from '~/types/api'

// Memasang atau mengimpor langganan company (platform admin).
// company & solution boleh diisi dari luar (mis. halaman langganan company) dan dikunci.
const props = defineProps<{ company?: { id: string, name: string } | null, solutionId?: string }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ created: [s: SubscriptionResponse] }>()

const { t } = useI18n()
const api = useApi()
const auth = useAuthStore()
const fetchAll = useFetchAll()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({
  company_id: '', solution_id: '', plan_id: '', cycle: '', status: 'active', auto_renew: true,
  current_period_start: '', current_period_end: '', trial_ends_at: '', custom_price: '', note: '',
})
const saving = ref(false)
const companies = ref<CompanyResponse[]>([])
const solutions = ref<SolutionResponse[]>([])
const plans = ref<PlanResponse[]>([])
const term = ref('')

watch(open, async (v) => {
  if (!v) return
  Object.assign(state, {
    company_id: '', solution_id: '', plan_id: '', cycle: '', status: 'active', auto_renew: true,
    current_period_start: '', current_period_end: '', trial_ends_at: '', custom_price: '', note: '',
  })
  term.value = ''
  if (props.company) state.company_id = props.company.id
  try {
    solutions.value = (await fetchAll<SolutionResponse>('/api/v1/solutions', { status: 'active' })).filter(s => s.id !== auth.solution?.id)
  } catch (err) {
    toastError(err, t('subscriptionCreateModal.toast.loadSolutionsFailed'))
  }
  if (props.solutionId) {
    state.solution_id = props.solutionId
    await loadPlans(props.solutionId)
  }
})

let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0
watch([term, open], () => {
  clearTimeout(timer)
  if (!open.value || props.company) return
  timer = setTimeout(async () => {
    const mySeq = ++seq
    try {
      const res = await api.get<CompanyResponse[]>('/api/v1/companies', { query: { search: term.value.trim() || undefined, status: 'active', limit: 20 } })
      if (mySeq === seq) companies.value = res.data
    } catch {
      if (mySeq === seq) companies.value = []
    }
  }, 250)
})

async function loadPlans(id: string) {
  Object.assign(state, { plan_id: '', cycle: '' })
  plans.value = []
  if (!id) return
  try {
    const list = await fetchAll<PlanResponse>(`/api/v1/solutions/${id}/plans`, { is_active: true })
    if (state.solution_id === id) plans.value = list
  } catch (err) {
    toastError(err, t('subscriptionCreateModal.toast.loadPlansFailed'))
  }
}
// Solution preset dimuat sendiri saat modal dibuka.
watch(() => state.solution_id, (id) => { if (id !== props.solutionId) loadPlans(id) })
const plan = computed(() => plans.value.find(p => p.id === state.plan_id))
const cycles = computed(() => (plan.value?.cycles ?? []).filter(c => c.is_active))
watch(plan, () => { state.cycle = cycles.value[0]?.code ?? '' })

const companyItems = computed(() => companies.value.map(c => ({ label: c.name, value: c.id, description: c.slug })))

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.company_id) errors.push({ name: 'company_id', message: t('subscriptionCreateModal.validation.companyRequired') })
  if (!s.solution_id) errors.push({ name: 'solution_id', message: t('subscriptionCreateModal.validation.solutionRequired') })
  if (!s.plan_id) errors.push({ name: 'plan_id', message: t('subscriptionCreateModal.validation.planRequired') })
  if (s.status === 'trialing' && !s.trial_ends_at && !plan.value?.trial_days) errors.push({ name: 'trial_ends_at', message: t('subscriptionCreateModal.validation.trialEndRequired') })
  if (s.status === 'trialing' && s.current_period_end) errors.push({ name: 'current_period_end', message: t('subscriptionCreateModal.validation.trialNoPeriodEnd') })
  if (s.custom_price && !/^\d{1,16}(\.\d{1,2})?$/.test(s.custom_price)) errors.push({ name: 'custom_price', message: t('subscriptionCreateModal.validation.priceFormat') })
  return errors
}

const iso = (d: string) => (d ? new Date(`${d}T00:00:00`).toISOString() : undefined)

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  const d = e.data
  try {
    const res = await api.post<SubscriptionResponse>(`/api/v1/companies/${d.company_id}/subscriptions`, {
      plan_id: d.plan_id, cycle: d.cycle, status: d.status, auto_renew: d.auto_renew, note: d.note.trim() || undefined,
      current_period_start: iso(d.current_period_start), current_period_end: iso(d.current_period_end), trial_ends_at: iso(d.trial_ends_at),
      custom_price: d.custom_price || undefined,
    })
    open.value = false
    emit('created', res.data)
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('subscriptionCreateModal.toast.createFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="t('subscriptionCreateModal.title')" :description="t('subscriptionCreateModal.description')" :ui="{ content: 'sm:max-w-2xl' }">
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('subscriptionCreateModal.fields.company.label')" name="company_id" required>
          <UInput v-if="company" :model-value="company.name" disabled class="w-full" />
          <USelectMenu v-else v-model="state.company_id" v-model:search-term="term" :items="companyItems" value-key="value" ignore-filter :placeholder="t('subscriptionCreateModal.fields.company.placeholder')" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('subscriptionCreateModal.fields.solution.label')" name="solution_id" required>
            <USelect v-model="state.solution_id" :items="solutions.map(s => ({ label: s.name, value: s.id }))" :disabled="!!solutionId" :placeholder="t('subscriptionCreateModal.fields.solution.placeholder')" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionCreateModal.fields.plan.label')" name="plan_id" required>
            <USelect v-model="state.plan_id" :items="plans.map(p => ({ label: p.is_public ? p.name : t('subscriptionCreateModal.fields.plan.nonPublic', { name: p.name }), value: p.id }))" :disabled="!plans.length" :placeholder="t('subscriptionCreateModal.fields.plan.placeholder')" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionCreateModal.fields.cycle')" name="cycle">
            <USelect v-model="state.cycle" :items="cycles.map(c => ({ label: cycleLabel(c.months), value: c.code }))" :disabled="!cycles.length" class="w-full" />
          </UFormField>
          <UFormField :label="t('common.status')" name="status">
            <USelect v-model="state.status" :items="[{ label: t('status.active'), value: 'active' }, { label: t('status.trialing'), value: 'trialing' }]" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionCreateModal.fields.periodStart.label')" name="current_period_start" :help="t('subscriptionCreateModal.fields.periodStart.help')">
            <UInput v-model="state.current_period_start" type="date" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionCreateModal.fields.periodEnd.label')" name="current_period_end" :help="t('subscriptionCreateModal.fields.periodEnd.help')">
            <UInput v-model="state.current_period_end" type="date" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionCreateModal.fields.trialEndsAt.label')" name="trial_ends_at" :help="state.status === 'active' ? t('subscriptionCreateModal.fields.trialEndsAt.help') : undefined">
            <UInput v-model="state.trial_ends_at" type="date" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionCreateModal.fields.customPrice')" name="custom_price">
            <UInput v-model="state.custom_price" inputmode="decimal" :placeholder="t('common.optional')" class="w-full" />
          </UFormField>
        </div>
        <USwitch v-model="state.auto_renew" :label="t('subscriptionCreateModal.fields.autoRenew.label')" :description="t('subscriptionCreateModal.fields.autoRenew.description')" />
        <UFormField :label="t('subscriptionCreateModal.fields.note.label')" name="note">
          <UTextarea v-model="state.note" :rows="2" maxlength="2000" :placeholder="t('subscriptionCreateModal.fields.note.placeholder')" class="w-full" />
        </UFormField>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ t('subscriptionCreateModal.title') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
