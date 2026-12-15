<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { BenefitEnforcement, BenefitResponse, BenefitValueType } from '~/types/api'

// Modal buat / ubah benefit manual (platform admin). Benefit hasil sync tidak lewat sini.
const props = defineProps<{ solutionId: string; benefit?: BenefitResponse | null }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [] }>()

const { t } = useI18n()
const api = useApi()
const toast = useToast()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({
  code: '', name: '', description: '', value_type: 'boolean' as BenefitValueType, aggregation_strategy: 'any_true', unit: '',
  metering: 'none', usage_reset: 'never', usage_source: 'reported', enforcement: 'report' as BenefitEnforcement, group_name: '', sort_order: 0,
})
const saving = ref(false)
const isEdit = computed(() => !!props.benefit)
const isNumber = computed(() => state.value_type === 'integer' || state.value_type === 'decimal')

const valueTypes = computed(() => [
  { label: t('benefitFormModal.valueTypes.boolean'), value: 'boolean' }, { label: t('benefitFormModal.valueTypes.integer'), value: 'integer' },
  { label: t('benefitFormModal.valueTypes.decimal'), value: 'decimal' }, { label: t('benefitFormModal.valueTypes.string'), value: 'string' },
  { label: t('benefitFormModal.valueTypes.json'), value: 'json' },
])
const AGGREGATIONS = ['any_true', 'sum', 'max', 'min', 'override'] as const
const aggregations = computed(() => AGGREGATIONS
  .filter(v => v === 'override' || (v === 'any_true' ? state.value_type === 'boolean' : isNumber.value))
  .map(v => ({ label: t(`benefitFormModal.aggregations.${v}`), value: v as string })))
const meterings = computed(() => [
  { label: t('benefitFormModal.meterings.none'), value: 'none' }, { label: t('benefitFormModal.meterings.counter'), value: 'counter' },
  { label: t('benefitFormModal.meterings.gauge'), value: 'gauge' },
])
const resets = computed(() => [
  { label: t('benefitFormModal.resets.never'), value: 'never' }, { label: t('benefitFormModal.resets.billingPeriod'), value: 'billing_period' },
  { label: t('benefitFormModal.resets.monthly'), value: 'monthly' },
])

watch(open, (v) => {
  if (!v) return
  const b = props.benefit
  Object.assign(state, {
    code: b?.code ?? '', name: b?.name ?? '', description: b?.description ?? '', value_type: b?.value_type ?? 'boolean',
    aggregation_strategy: b?.aggregation_strategy ?? 'any_true', unit: b?.unit ?? '', metering: b?.metering ?? 'none',
    usage_reset: b?.usage_reset ?? 'never', usage_source: b?.usage_source ?? 'reported', enforcement: b?.enforcement ?? 'report',
    group_name: b?.group_name ?? '', sort_order: b?.sort_order ?? 0,
  })
})
// Pilihan yang tidak lagi berlaku untuk jenis nilainya dikembalikan ke yang sah.
watch(() => state.value_type, () => {
  if (!aggregations.value.some(a => a.value === state.aggregation_strategy)) state.aggregation_strategy = aggregations.value[0]!.value
  if (!isNumber.value) state.metering = 'none'
})
const usageSources = computed(() => [
  { label: t('benefitFormModal.usageSources.reported'), value: 'reported' }, { label: t('benefitFormModal.usageSources.platformMembers'), value: 'platform.members' },
  { label: t('benefitFormModal.usageSources.platformBranches'), value: 'platform.branches' },
])
const canUsePlatform = computed(() => state.value_type === 'integer' && state.metering === 'gauge')
watch(canUsePlatform, (ok) => { if (!ok) state.usage_source = 'reported' })
// Penegakan batas hanya untuk jumlah cabang: aplikasi hanya memakai cabang yang diaktifkan.
const enforcements = computed(() => [
  { label: t('benefitFormModal.enforcements.report'), value: 'report' }, { label: t('benefitFormModal.enforcements.hard'), value: 'hard' },
])
const limitsBranches = computed(() => state.usage_source === 'platform.branches')
watch(limitsBranches, (ok) => { if (!ok) state.enforcement = 'report' })
watch(() => state.metering, (m) => { if (m !== 'counter') state.usage_reset = 'never' })

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('benefitFormModal.validation.nameRequired') })
  if (!isEdit.value && !/^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/.test(s.code)) {
    errors.push({ name: 'code', message: t('benefitFormModal.validation.codeFormat') })
  }
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  const d = e.data
  const body = {
    name: d.name.trim(), description: d.description.trim(), aggregation_strategy: d.aggregation_strategy, unit: d.unit.trim(),
    usage_reset: d.usage_reset, group_name: d.group_name.trim(), sort_order: d.sort_order || 0, enforcement: d.enforcement,
  }
  try {
    if (props.benefit) await api.patch(`/api/v1/benefits/${props.benefit.id}`, body)
    else await api.post(`/api/v1/solutions/${props.solutionId}/benefits`, { ...body, code: d.code, value_type: d.value_type, metering: d.metering, usage_source: d.usage_source })
    toast.add({ title: props.benefit ? t('benefitFormModal.toast.updated') : t('benefitFormModal.toast.created'), color: 'success' })
    open.value = false
    emit('saved')
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('benefitFormModal.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="isEdit ? t('benefitFormModal.editTitle') : t('benefitFormModal.createTitle')"
    :description="isEdit ? t('benefitFormModal.editDescription') : t('benefitFormModal.createDescription')"
  >
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="state.name" class="w-full" autofocus />
        </UFormField>
        <UFormField :label="t('common.code')" name="code" :required="!isEdit" :help="isEdit ? undefined : t('benefitFormModal.fields.code.help')">
          <UInput v-model="state.code" :disabled="isEdit" class="w-full font-mono" />
        </UFormField>
        <UFormField :label="t('common.description')" name="description">
          <UTextarea v-model="state.description" :rows="2" :placeholder="t('common.optional')" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('benefitFormModal.fields.valueType')" name="value_type">
            <USelect v-model="state.value_type" :items="valueTypes" :disabled="isEdit" class="w-full" />
          </UFormField>
          <UFormField :label="t('benefitFormModal.fields.aggregation')" name="aggregation_strategy">
            <USelect v-model="state.aggregation_strategy" :items="aggregations" class="w-full" />
          </UFormField>
          <UFormField v-if="isNumber" :label="t('benefitFormModal.fields.metering')" name="metering">
            <USelect v-model="state.metering" :items="meterings" :disabled="isEdit" class="w-full" />
          </UFormField>
          <UFormField v-if="canUsePlatform" :label="t('benefitFormModal.fields.usageSource')" name="usage_source">
            <USelect v-model="state.usage_source" :items="usageSources" :disabled="isEdit" class="w-full" />
          </UFormField>
          <UFormField
            v-if="limitsBranches"
            :label="t('benefitFormModal.fields.enforcement.label')"
            name="enforcement"
            :help="t('benefitFormModal.fields.enforcement.help')"
          >
            <USelect v-model="state.enforcement" :items="enforcements" class="w-full" />
          </UFormField>
          <UFormField v-if="state.metering === 'counter'" :label="t('benefitFormModal.fields.usageReset')" name="usage_reset">
            <USelect v-model="state.usage_reset" :items="resets" class="w-full" />
          </UFormField>
          <UFormField v-if="isNumber" :label="t('benefitFormModal.fields.unit.label')" name="unit">
            <UInput v-model="state.unit" maxlength="50" :placeholder="t('benefitFormModal.fields.unit.placeholder')" class="w-full" />
          </UFormField>
          <UFormField :label="t('benefitFormModal.fields.group')" name="group_name">
            <UInput v-model="state.group_name" maxlength="100" :placeholder="t('common.optional')" class="w-full" />
          </UFormField>
          <UFormField :label="t('benefitFormModal.fields.sortOrder')" name="sort_order">
            <UInputNumber v-model="state.sort_order" class="w-32" />
          </UFormField>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? t('common.save') : t('benefitFormModal.createTitle') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
