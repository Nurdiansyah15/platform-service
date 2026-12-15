<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { BenefitResponse, PlanResponse } from '~/types/api'

// Modal buat / ubah plan (platform admin). Kode plan dan masa siklus yang ada tidak dapat diubah.
const props = defineProps<{ solutionId: string; plan?: PlanResponse | null }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [] }>()

interface CycleState { code: string; months: number; price: string; is_active: boolean; existing: boolean }

const { t } = useI18n()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({
  code: '', name: '', description: '', currency: 'IDR', price_model: 'flat' as PlanResponse['price_model'],
  unit_benefit_id: undefined as string | undefined, trial_days: 0, sort_order: 0,
  is_active: true, is_public: true, self_service: false, is_default: false, is_featured: false,
  cycles: [] as CycleState[],
})
const codeTouched = ref(false)
const saving = ref(false)
const isEdit = computed(() => !!props.plan)
const units = ref<BenefitResponse[]>([])
const unitItems = computed(() => units.value
  .filter(b => b.status === 'active' || b.id === state.unit_benefit_id)
  .map(b => ({ label: b.name, value: b.id })))

const priceModels = computed(() => [
  { label: t('planFormModal.priceModels.flat'), value: 'flat' },
  { label: t('planFormModal.priceModels.perUnit'), value: 'per_unit' },
  { label: t('planFormModal.priceModels.custom'), value: 'custom' },
])

watch(open, async (v) => {
  if (!v) return
  codeTouched.value = false
  const p = props.plan
  Object.assign(state, {
    code: p?.code ?? '', name: p?.name ?? '', description: p?.description ?? '', currency: p?.currency ?? 'IDR',
    price_model: p?.price_model ?? 'flat', unit_benefit_id: p?.unit_benefit_id ?? undefined,
    trial_days: p?.trial_days ?? 0, sort_order: p?.sort_order ?? 0, is_active: p?.is_active ?? true,
    is_public: p?.is_public ?? true, self_service: p?.self_service ?? false, is_default: p?.is_default ?? false,
    is_featured: p?.is_featured ?? false,
    cycles: p
      ? p.cycles.map(c => ({ code: c.code, months: c.months, price: c.price, is_active: c.is_active, existing: true }))
      : [{ code: 'monthly', months: 1, price: '0', is_active: true, existing: false }],
  })
  try {
    const all = await fetchAll<BenefitResponse>(`/api/v1/solutions/${props.solutionId}/benefits`)
    units.value = all.filter(b => b.value_type === 'integer' || b.value_type === 'decimal')
  } catch (err) {
    toastError(err, t('planFormModal.toast.loadBenefitsFailed'))
  }
})
watch(() => state.name, (name) => {
  if (!isEdit.value && !codeTouched.value) state.code = slugify(name)
})
watch(() => state.is_public, (v) => { if (!v) state.self_service = false })

function addCycle() {
  state.cycles.push({ code: '', months: 12, price: '0', is_active: true, existing: false })
}

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('planFormModal.validation.nameRequired') })
  if (!isEdit.value && !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(s.code)) errors.push({ name: 'code', message: t('planFormModal.validation.codeFormat') })
  if (!/^[A-Za-z]{3}$/.test(s.currency)) errors.push({ name: 'currency', message: t('planFormModal.validation.currencyFormat') })
  if (s.price_model === 'per_unit' && !s.unit_benefit_id) errors.push({ name: 'unit_benefit_id', message: t('planFormModal.validation.unitRequired') })
  if (!s.cycles.some(c => c.is_active)) errors.push({ name: 'cycles', message: t('planFormModal.validation.cycleActiveRequired') })
  const seen = new Set<string>()
  s.cycles.forEach((c, i) => {
    if (!/^[a-z][a-z0-9_-]{0,29}$/.test(c.code)) errors.push({ name: `cycles.${i}.code`, message: t('planFormModal.validation.cycleCodeFormat') })
    else if (seen.has(c.code)) errors.push({ name: `cycles.${i}.code`, message: t('planFormModal.validation.cycleCodeTaken') })
    seen.add(c.code)
    if (!/^\d{1,16}(\.\d{1,2})?$/.test(c.price)) errors.push({ name: `cycles.${i}.price`, message: t('planFormModal.validation.priceFormat') })
  })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  const d = e.data
  const body = {
    name: d.name.trim(), description: d.description.trim(), currency: d.currency.toUpperCase(), price_model: d.price_model,
    unit_benefit_id: d.price_model === 'per_unit' ? d.unit_benefit_id : undefined, trial_days: d.trial_days || 0, sort_order: d.sort_order || 0,
    is_active: d.is_active, is_public: d.is_public, self_service: d.self_service, is_default: d.is_default, is_featured: d.is_featured,
    cycles: d.cycles.map(({ code, months, price, is_active }) => ({ code, months, price, is_active })),
  }
  try {
    if (props.plan) await api.patch(`/api/v1/plans/${props.plan.id}`, body)
    else await api.post(`/api/v1/solutions/${props.solutionId}/plans`, { ...body, code: d.code })
    toast.add({ title: props.plan ? t('planFormModal.toast.updated') : t('planFormModal.toast.created'), color: 'success' })
    open.value = false
    emit('saved')
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('planFormModal.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="isEdit ? t('planFormModal.editTitle') : t('planFormModal.createTitle')"
    :description="t('planFormModal.description')"
    :ui="{ content: 'sm:max-w-2xl' }"
  >
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('common.name')" name="name" required>
            <UInput v-model="state.name" class="w-full" autofocus />
          </UFormField>
          <UFormField :label="t('common.code')" name="code" :required="!isEdit" :help="isEdit ? t('planFormModal.fields.code.help') : undefined">
            <UInput v-model="state.code" :disabled="isEdit" class="w-full font-mono" @update:model-value="codeTouched = true" />
          </UFormField>
        </div>
        <UFormField :label="t('common.description')" name="description">
          <UTextarea v-model="state.description" :rows="2" :placeholder="t('common.optional')" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('planFormModal.fields.priceModel')" name="price_model">
            <USelect v-model="state.price_model" :items="priceModels" class="w-full" />
          </UFormField>
          <UFormField v-if="state.price_model === 'per_unit'" :label="t('planFormModal.fields.unit.label')" name="unit_benefit_id" required>
            <USelect v-model="state.unit_benefit_id" :items="unitItems" :placeholder="t('planFormModal.fields.unit.placeholder')" class="w-full" />
          </UFormField>
          <UFormField :label="t('planFormModal.fields.currency')" name="currency">
            <UInput v-model="state.currency" maxlength="3" class="w-24 uppercase" />
          </UFormField>
        </div>

        <UFormField :label="t('planFormModal.fields.cycles.label')" name="cycles" :help="t('planFormModal.fields.cycles.help')">
          <div class="space-y-2">
            <div v-for="(c, i) in state.cycles" :key="i" class="flex flex-wrap items-start gap-2">
              <UFormField :name="`cycles.${i}.code`">
                <UInput v-model="c.code" :disabled="c.existing" placeholder="yearly" :aria-label="t('planFormModal.fields.cycles.code')" class="w-32 font-mono" />
              </UFormField>
              <UInputNumber v-model="c.months" :disabled="c.existing" :min="1" :max="120" :aria-label="t('planFormModal.fields.cycles.months')" class="w-28" />
              <span class="self-center text-sm text-muted">{{ t('planFormModal.fields.cycles.monthsUnit') }}</span>
              <UFormField :name="`cycles.${i}.price`">
                <UInput v-model="c.price" inputmode="decimal" :aria-label="t('planFormModal.fields.cycles.price')" class="w-36" />
              </UFormField>
              <USwitch v-model="c.is_active" :aria-label="t('planFormModal.fields.cycles.active')" class="self-center" />
              <UButton v-if="!c.existing" icon="i-lucide-x" color="neutral" variant="ghost" :aria-label="t('planFormModal.fields.cycles.remove')" @click="state.cycles.splice(i, 1)" />
            </div>
            <UButton icon="i-lucide-plus" size="sm" color="neutral" variant="subtle" @click="addCycle">{{ t('planFormModal.fields.cycles.add') }}</UButton>
          </div>
        </UFormField>

        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('planFormModal.fields.trialDays')" name="trial_days">
            <UInputNumber v-model="state.trial_days" :min="0" :max="365" class="w-32" />
          </UFormField>
          <UFormField :label="t('planFormModal.fields.sortOrder')" name="sort_order">
            <UInputNumber v-model="state.sort_order" class="w-32" />
          </UFormField>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <USwitch v-model="state.is_active" :label="t('planFormModal.fields.isActive.label')" :description="t('planFormModal.fields.isActive.description')" />
          <USwitch v-model="state.is_public" :label="t('planFormModal.fields.isPublic.label')" :description="t('planFormModal.fields.isPublic.description')" />
          <USwitch v-model="state.self_service" :disabled="!state.is_public" :label="t('planFormModal.fields.selfService.label')" :description="t('planFormModal.fields.selfService.description')" />
          <USwitch v-model="state.is_default" :label="t('planFormModal.fields.isDefault.label')" :description="t('planFormModal.fields.isDefault.description')" />
          <USwitch v-model="state.is_featured" :label="t('planFormModal.fields.isFeatured.label')" :description="t('planFormModal.fields.isFeatured.description')" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? t('common.save') : t('planFormModal.createTitle') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
