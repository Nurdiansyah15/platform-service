<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { BenefitResponse, OverrideResponse } from '~/types/api'

// Penyesuaian nilai benefit untuk satu company (platform admin).
const props = defineProps<{ companyId: string; solutionId: string }>()
const emit = defineEmits<{ changed: [] }>()

const { t } = useI18n()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const base = computed(() => `/api/v1/companies/${props.companyId}/solutions/${props.solutionId}/overrides`)
const items = ref<OverrideResponse[]>([])
const benefits = ref<BenefitResponse[]>([])
async function load() {
  try {
    const [o, b] = await Promise.all([
      api.get<OverrideResponse[]>(base.value),
      fetchAll<BenefitResponse>(`/api/v1/solutions/${props.solutionId}/benefits`, { status: 'active' }),
    ])
    items.value = o.data
    benefits.value = b
  } catch (err) {
    toastError(err, t('overrideCard.toast.loadFailed'))
  }
}
watch(base, load, { immediate: true })

const open = ref(false)
const saving = ref(false)
const state = reactive({ code: '', bool: true, unlimited: false, text: '', reason: '', expires: '' })
const editing = ref(false)
const benefit = computed(() => benefits.value.find(b => b.code === state.code))
const isNumber = computed(() => ['integer', 'decimal'].includes(benefit.value?.value_type ?? ''))

function openForm(o?: OverrideResponse) {
  editing.value = !!o
  Object.assign(state, {
    code: o?.benefit_code ?? '', bool: o ? o.value === true : true, unlimited: o?.value === -1,
    text: !o || o.value === -1 ? '' : typeof o.value === 'object' ? JSON.stringify(o.value) : String(o.value),
    reason: o?.reason ?? '', expires: '',
  })
  open.value = true
}

function parsed(): unknown {
  const type = benefit.value!.value_type
  if (type === 'boolean') return state.bool
  if (type === 'string') return state.text
  if (type === 'json') return JSON.parse(state.text)
  return state.unlimited ? -1 : Number(state.text)
}

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  const type = benefit.value?.value_type
  if (!type) errors.push({ name: 'code', message: t('overrideCard.validation.benefitRequired') })
  if (type === 'integer' && !s.unlimited && !/^\d{1,15}$/.test(s.text.trim())) errors.push({ name: 'text', message: t('overrideCard.validation.integer') })
  if (type === 'decimal' && !s.unlimited && !/^\d{1,12}(\.\d{1,3})?$/.test(s.text.trim())) errors.push({ name: 'text', message: t('overrideCard.validation.decimal') })
  if (type === 'json') {
    try {
      JSON.parse(s.text)
    } catch {
      errors.push({ name: 'text', message: t('overrideCard.validation.json') })
    }
  }
  if (!s.reason.trim()) errors.push({ name: 'reason', message: t('overrideCard.validation.reasonRequired') })
  if (s.expires && new Date(`${s.expires}T23:59:59`) <= new Date()) errors.push({ name: 'expires', message: t('overrideCard.validation.expiresFuture') })
  return errors
}

async function onSubmit(_: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    await api.put(`${base.value}/${encodeURIComponent(state.code)}`, {
      value: parsed(), reason: state.reason.trim(), expires_at: state.expires ? new Date(`${state.expires}T23:59:59`).toISOString() : null,
    })
    toast.add({ title: t('overrideCard.toast.set'), color: 'success' })
    open.value = false
    await load()
    emit('changed')
  } catch (err) {
    toastError(err, t('overrideCard.toast.setFailed'))
  } finally {
    saving.value = false
  }
}

async function remove(o: OverrideResponse) {
  const ok = await confirm({ title: t('overrideCard.confirm.removeTitle', { name: o.name }), description: t('overrideCard.confirm.removeDescription'), confirmLabel: t('overrideCard.confirm.removeLabel') })
  if (!ok) return
  try {
    await api.del(`${base.value}/${encodeURIComponent(o.benefit_code)}`)
    toast.add({ title: t('overrideCard.toast.removed'), color: 'success' })
    await load()
    emit('changed')
  } catch (err) {
    toastError(err)
  }
}
</script>

<template>
  <SectionCard :title="t('overrideCard.title')" :description="t('overrideCard.description')">
    <template #actions>
      <UButton size="sm" variant="outline" icon="i-lucide-plus" @click="openForm()">{{ t('common.add') }}</UButton>
    </template>
    <p v-if="!items.length" class="text-sm text-muted">{{ t('overrideCard.empty') }}</p>
    <ul v-else class="divide-y divide-default text-sm">
      <li v-for="o in items" :key="o.benefit_id" class="flex flex-wrap items-center justify-between gap-2 py-2">
        <div class="min-w-0">
          <p class="text-highlighted">{{ o.name }}: {{ benefitValueLabel(o.value) }} <UBadge v-if="!o.active" size="sm" color="neutral" variant="subtle">{{ t('status.expired') }}</UBadge></p>
          <p class="text-muted">{{ o.reason }}<template v-if="o.expires_at"> · {{ t('overrideCard.until', { date: formatDate(o.expires_at) }) }}</template></p>
        </div>
        <div class="flex gap-1">
          <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-pencil" :aria-label="t('overrideCard.editAria', { name: o.name })" @click="openForm(o)" />
          <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-trash-2" :aria-label="t('overrideCard.removeAria', { name: o.name })" @click="remove(o)" />
        </div>
      </li>
    </ul>

    <UModal v-model:open="open" :title="editing ? t('overrideCard.editTitle') : t('overrideCard.addTitle')">
      <template #body>
        <UForm :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField :label="t('overrideCard.fields.benefit.label')" name="code" required>
            <USelectMenu v-model="state.code" :items="benefits.map(b => ({ label: b.name, value: b.code, description: b.code }))" value-key="value" :disabled="editing" :placeholder="t('overrideCard.fields.benefit.placeholder')" class="w-full" />
          </UFormField>
          <template v-if="benefit">
            <URadioGroup v-if="benefit.value_type === 'boolean'" v-model="state.bool" :items="[{ label: t('common.yes'), value: true }, { label: t('common.no'), value: false }]" />
            <template v-else>
              <UCheckbox v-if="isNumber" v-model="state.unlimited" :label="t('catalog.unlimited')" />
              <UFormField v-if="!state.unlimited" :label="t('overrideCard.fields.value')" name="text">
                <UInput v-model="state.text" :inputmode="isNumber ? 'decimal' : 'text'" class="w-full" />
              </UFormField>
            </template>
          </template>
          <UFormField :label="t('overrideCard.fields.reason')" name="reason" required>
            <UInput v-model="state.reason" maxlength="500" class="w-full" />
          </UFormField>
          <UFormField :label="t('overrideCard.fields.expires.label')" name="expires" :help="t('overrideCard.fields.expires.help')">
            <UInput v-model="state.expires" type="date" class="w-full" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="saving">{{ t('common.save') }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>
  </SectionCard>
</template>
