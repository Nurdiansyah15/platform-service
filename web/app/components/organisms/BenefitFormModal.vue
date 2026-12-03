<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { BenefitEnforcement, BenefitResponse, BenefitValueType } from '~/types/api'

// Modal buat / ubah benefit manual (platform admin). Benefit hasil sync tidak lewat sini.
const props = defineProps<{ solutionId: string; benefit?: BenefitResponse | null }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [] }>()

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

const valueTypes = [
  { label: 'Ya / tidak', value: 'boolean' }, { label: 'Bilangan bulat', value: 'integer' }, { label: 'Desimal', value: 'decimal' },
  { label: 'Teks', value: 'string' }, { label: 'JSON', value: 'json' },
]
const AGGREGATIONS = [
  { label: 'Salah satu ya', value: 'any_true' }, { label: 'Dijumlahkan', value: 'sum' }, { label: 'Terbesar', value: 'max' },
  { label: 'Terkecil', value: 'min' }, { label: 'Add-on menimpa plan', value: 'override' },
]
const aggregations = computed(() => AGGREGATIONS.filter(a => a.value === 'override'
  || (a.value === 'any_true' ? state.value_type === 'boolean' : isNumber.value)))
const meterings = [
  { label: 'Tidak diukur', value: 'none' }, { label: 'Penghitung (bertambah)', value: 'counter' }, { label: 'Jumlah saat ini', value: 'gauge' },
]
const resets = [
  { label: 'Tidak pernah', value: 'never' }, { label: 'Tiap periode langganan', value: 'billing_period' }, { label: 'Tiap bulan kalender', value: 'monthly' },
]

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
const usageSources = [
  { label: 'Laporan solution', value: 'reported' }, { label: 'Jumlah pengguna di platform', value: 'platform.members' },
  { label: 'Jumlah cabang di platform', value: 'platform.branches' },
]
const canUsePlatform = computed(() => state.value_type === 'integer' && state.metering === 'gauge')
watch(canUsePlatform, (ok) => { if (!ok) state.usage_source = 'reported' })
// Penegakan batas hanya untuk jumlah cabang: aplikasi hanya memakai cabang yang diaktifkan.
const enforcements = [
  { label: 'Hanya dilaporkan', value: 'report' }, { label: 'Batasi cabang aktif aplikasi', value: 'hard' },
]
const limitsBranches = computed(() => state.usage_source === 'platform.branches')
watch(limitsBranches, (ok) => { if (!ok) state.enforcement = 'report' })
watch(() => state.metering, (m) => { if (m !== 'counter') state.usage_reset = 'never' })

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: 'Nama wajib diisi' })
  if (!isEdit.value && !/^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/.test(s.code)) {
    errors.push({ name: 'code', message: 'Huruf kecil, angka, garis bawah; boleh berjenjang dengan titik' })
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
    toast.add({ title: props.benefit ? 'Benefit diperbarui' : 'Benefit dibuat', color: 'success' })
    open.value = false
    emit('saved')
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, 'Gagal menyimpan benefit')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="isEdit ? 'Ubah benefit' : 'Buat benefit'"
    :description="isEdit ? 'Kode, jenis nilai, dan pengukuran tidak bisa diubah. Cara menggabungkan langsung berlaku untuk langganan berjalan.' : 'Fitur atau batas yang diberikan plan dan add-on.'"
  >
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField label="Nama" name="name" required>
          <UInput v-model="state.name" class="w-full" autofocus />
        </UFormField>
        <UFormField label="Kode" name="code" :required="!isEdit" :help="isEdit ? undefined : 'Dipakai di kode solution, mis. report.export.'">
          <UInput v-model="state.code" :disabled="isEdit" class="w-full font-mono" />
        </UFormField>
        <UFormField label="Deskripsi" name="description">
          <UTextarea v-model="state.description" :rows="2" placeholder="Opsional" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField label="Jenis nilai" name="value_type">
            <USelect v-model="state.value_type" :items="valueTypes" :disabled="isEdit" class="w-full" />
          </UFormField>
          <UFormField label="Cara menggabungkan" name="aggregation_strategy">
            <USelect v-model="state.aggregation_strategy" :items="aggregations" class="w-full" />
          </UFormField>
          <UFormField v-if="isNumber" label="Pengukuran" name="metering">
            <USelect v-model="state.metering" :items="meterings" :disabled="isEdit" class="w-full" />
          </UFormField>
          <UFormField v-if="canUsePlatform" label="Sumber pemakaian" name="usage_source">
            <USelect v-model="state.usage_source" :items="usageSources" :disabled="isEdit" class="w-full" />
          </UFormField>
          <UFormField
            v-if="limitsBranches"
            label="Penegakan batas"
            name="enforcement"
            help="Dibatasi: perusahaan memilih cabang yang aktif di aplikasi, sebanyak batas plan."
          >
            <USelect v-model="state.enforcement" :items="enforcements" class="w-full" />
          </UFormField>
          <UFormField v-if="state.metering === 'counter'" label="Diulang dari nol" name="usage_reset">
            <USelect v-model="state.usage_reset" :items="resets" class="w-full" />
          </UFormField>
          <UFormField v-if="isNumber" label="Satuan" name="unit">
            <UInput v-model="state.unit" maxlength="50" placeholder="mis. orang" class="w-full" />
          </UFormField>
          <UFormField label="Grup" name="group_name">
            <UInput v-model="state.group_name" maxlength="100" placeholder="Opsional" class="w-full" />
          </UFormField>
          <UFormField label="Urutan tampil" name="sort_order">
            <UInputNumber v-model="state.sort_order" class="w-32" />
          </UFormField>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">Batal</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? 'Simpan' : 'Buat benefit' }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
