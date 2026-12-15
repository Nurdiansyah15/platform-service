<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { AddonResponse, AssignedBenefitResponse, BenefitResponse, PlanResponse } from '~/types/api'

// Matriks benefit (baris) × plan / add-on (kolom). Sel diubah satu per satu.
const props = defineProps<{ kind: 'plans' | 'addons'; solutionId: string; items: (PlanResponse | AddonResponse)[] }>()
const emit = defineEmits<{ changed: [] }>()

const { t } = useI18n()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()

const benefits = ref<BenefitResponse[]>([])
const values = ref<Record<string, Record<string, unknown>>>({})
const loading = ref(false)
const error = ref('')

let seq = 0
async function load() {
  const mySeq = ++seq
  loading.value = true
  error.value = ''
  try {
    const [list, assigned] = await Promise.all([
      fetchAll<BenefitResponse>(`/api/v1/solutions/${props.solutionId}/benefits`, { sort_by: 'sort_order' }),
      Promise.all(props.items.map(i => api.get<AssignedBenefitResponse[]>(`/api/v1/${props.kind}/${i.id}/benefits`))),
    ])
    if (mySeq !== seq) return
    benefits.value = list
    values.value = Object.fromEntries(props.items.map((item, idx) => [item.id, toMap(assigned[idx]!.data)]))
  } catch (err) {
    if (mySeq === seq) error.value = (err as { message?: string }).message || t('benefitMatrix.toast.loadFailed')
  } finally {
    if (mySeq === seq) loading.value = false
  }
}
watch(() => props.items, load, { immediate: true })

function toMap(list: AssignedBenefitResponse[]) {
  return Object.fromEntries(list.map(b => [b.benefit_id, b.value]))
}
const isSet = (itemId: string, benefitId: string) => values.value[itemId]?.[benefitId] !== undefined

// Benefit usang hanya ditampilkan bila masih terpasang.
const groups = computed(() => {
  const out = new Map<string, BenefitResponse[]>()
  for (const b of benefits.value) {
    if (b.status === 'deprecated' && !props.items.some(i => isSet(i.id, b.id))) continue
    const key = b.group_name ?? t('benefitMatrix.otherGroup')
    out.set(key, [...(out.get(key) ?? []), b])
  }
  return [...out.entries()]
})

const cell = ref<{ item: PlanResponse | AddonResponse; benefit: BenefitResponse } | null>(null)
const open = computed({ get: () => !!cell.value, set: (v) => { if (!v) cell.value = null } })
const saving = ref(false)
const state = reactive({ granted: true, unlimited: false, bool: true, text: '' })
const isNumber = computed(() => ['integer', 'decimal'].includes(cell.value?.benefit.value_type ?? ''))

function edit(item: PlanResponse | AddonResponse, benefit: BenefitResponse) {
  const v = values.value[item.id]?.[benefit.id]
  // Benefit usang tidak dapat dipasang baru.
  if (v === undefined && benefit.status === 'deprecated') return
  Object.assign(state, {
    granted: true,
    unlimited: v === -1,
    bool: v === undefined ? true : v === true,
    text: v === undefined || v === -1 ? '' : benefit.value_type === 'json' ? JSON.stringify(v, null, 2) : String(v),
  })
  cell.value = { item, benefit }
}

function parsed(): unknown {
  const type = cell.value!.benefit.value_type
  if (type === 'boolean') return state.bool
  if (type === 'string') return state.text
  if (type === 'json') return JSON.parse(state.text)
  return state.unlimited ? -1 : Number(state.text)
}

function validate(s: typeof state): FormError[] {
  const type = cell.value?.benefit.value_type
  if (!s.granted || !type) return []
  if (type === 'integer' && !s.unlimited && !/^\d{1,15}$/.test(s.text.trim())) return [{ name: 'text', message: t('benefitMatrix.validation.integer') }]
  if (type === 'decimal' && !s.unlimited && !/^\d{1,12}(\.\d{1,3})?$/.test(s.text.trim())) return [{ name: 'text', message: t('benefitMatrix.validation.decimal') }]
  if (type === 'json') {
    try {
      const v = JSON.parse(s.text)
      if (typeof v !== 'object' || v === null) throw new Error()
    } catch {
      return [{ name: 'text', message: t('benefitMatrix.validation.json') }]
    }
  }
  return []
}

async function onSubmit(_: FormSubmitEvent<typeof state>) {
  const { item, benefit } = cell.value!
  const path = `/api/v1/${props.kind}/${item.id}/benefits/${benefit.id}`
  if (!state.granted && !isSet(item.id, benefit.id)) {
    cell.value = null
    return
  }
  saving.value = true
  try {
    const res = state.granted
      ? await api.put<AssignedBenefitResponse[]>(path, { value: parsed() })
      : await api.del<AssignedBenefitResponse[]>(path)
    values.value = { ...values.value, [item.id]: toMap(res.data) }
    cell.value = null
    toast.add({ title: t('benefitMatrix.toast.saved'), color: 'success' })
    emit('changed')
  } catch (err) {
    toastError(err, t('benefitMatrix.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div>
    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <USkeleton v-else-if="loading && !benefits.length" class="h-40 w-full" />
    <UEmpty
      v-else-if="!groups.length"
      icon="i-lucide-list-checks"
      :title="t('benefitMatrix.empty.title')"
      :description="t('benefitMatrix.empty.description')"
      variant="naked"
    />
    <div v-else class="overflow-x-auto rounded-lg border border-default">
      <table class="w-full text-sm">
        <thead>
          <tr class="border-b border-default text-left">
            <th scope="col" class="px-4 py-3 font-semibold">{{ t('benefitMatrix.benefitColumn') }}</th>
            <th v-for="i in items" :key="i.id" scope="col" class="min-w-32 px-4 py-3 font-semibold">{{ i.name }}</th>
          </tr>
        </thead>
        <tbody v-for="[group, rows] in groups" :key="group">
          <tr v-if="groups.length > 1" class="border-b border-default bg-elevated/50">
            <th :colspan="items.length + 1" scope="colgroup" class="px-4 py-1.5 text-left text-xs font-medium text-muted">{{ group }}</th>
          </tr>
          <tr v-for="b in rows" :key="b.id" class="border-b border-default last:border-b-0">
            <th scope="row" class="px-4 py-2 text-left font-normal">
              <p class="text-highlighted">{{ b.name }} <StatusBadge v-if="b.status === 'deprecated'" :status="b.status" /></p>
              <p class="font-mono text-xs text-muted">{{ b.code }}</p>
            </th>
            <td v-for="i in items" :key="i.id" class="px-2 py-1">
              <UButton
                color="neutral"
                variant="ghost"
                size="sm"
                :class="isSet(i.id, b.id) ? '' : 'text-dimmed'"
                :aria-label="t('benefitMatrix.editCell', { benefit: b.name, item: i.name, value: benefitValueLabel(values[i.id]?.[b.id], b) })"
                @click="edit(i, b)"
              >
                <span class="max-w-40 truncate">{{ benefitValueLabel(values[i.id]?.[b.id], b) }}</span>
              </UButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <UModal v-model:open="open" :title="cell?.benefit.name" :description="cell?.item.name">
      <template #body>
        <UForm v-if="cell" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <USwitch v-model="state.granted" :label="t('benefitMatrix.fields.granted')" />
          <template v-if="state.granted">
            <URadioGroup
              v-if="cell.benefit.value_type === 'boolean'"
              v-model="state.bool"
              :items="[{ label: t('common.yes'), value: true }, { label: t('common.no'), value: false }]"
            />
            <template v-else>
              <UCheckbox v-if="isNumber" v-model="state.unlimited" :label="t('catalog.unlimited')" />
              <UFormField v-if="!state.unlimited" :label="t('benefitMatrix.fields.value')" name="text" :required="cell.benefit.value_type !== 'string'">
                <UTextarea v-if="cell.benefit.value_type === 'json'" v-model="state.text" :rows="6" class="w-full font-mono" />
                <UInput v-else v-model="state.text" :inputmode="isNumber ? 'decimal' : 'text'" class="w-full" autofocus>
                  <template v-if="cell.benefit.unit" #trailing><span class="text-xs text-muted">{{ cell.benefit.unit }}</span></template>
                </UInput>
              </UFormField>
            </template>
          </template>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="saving">{{ t('common.save') }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>
  </div>
</template>
