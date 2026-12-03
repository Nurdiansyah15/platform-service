<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { BenefitResponse, OverrideResponse } from '~/types/api'

// Penyesuaian nilai benefit untuk satu company (platform admin).
const props = defineProps<{ companyId: string; solutionId: string }>()
const emit = defineEmits<{ changed: [] }>()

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
    toastError(err, 'Gagal memuat penyesuaian')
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
  if (!type) errors.push({ name: 'code', message: 'Pilih benefit' })
  if (type === 'integer' && !s.unlimited && !/^\d{1,15}$/.test(s.text.trim())) errors.push({ name: 'text', message: 'Isi bilangan bulat 0 atau lebih' })
  if (type === 'decimal' && !s.unlimited && !/^\d{1,12}(\.\d{1,3})?$/.test(s.text.trim())) errors.push({ name: 'text', message: 'Isi angka 0 atau lebih' })
  if (type === 'json') {
    try {
      JSON.parse(s.text)
    } catch {
      errors.push({ name: 'text', message: 'JSON tidak valid' })
    }
  }
  if (!s.reason.trim()) errors.push({ name: 'reason', message: 'Alasan wajib diisi' })
  if (s.expires && new Date(`${s.expires}T23:59:59`) <= new Date()) errors.push({ name: 'expires', message: 'Harus di masa depan' })
  return errors
}

async function onSubmit(_: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    await api.put(`${base.value}/${encodeURIComponent(state.code)}`, {
      value: parsed(), reason: state.reason.trim(), expires_at: state.expires ? new Date(`${state.expires}T23:59:59`).toISOString() : null,
    })
    toast.add({ title: 'Penyesuaian dipasang', color: 'success' })
    open.value = false
    await load()
    emit('changed')
  } catch (err) {
    toastError(err, 'Gagal memasang penyesuaian')
  } finally {
    saving.value = false
  }
}

async function remove(o: OverrideResponse) {
  const ok = await confirm({ title: `Lepas penyesuaian ${o.name}?`, description: 'Hak kembali mengikuti plan dan add-on.', confirmLabel: 'Lepas' })
  if (!ok) return
  try {
    await api.del(`${base.value}/${encodeURIComponent(o.benefit_code)}`)
    toast.add({ title: 'Penyesuaian dilepas', color: 'success' })
    await load()
    emit('changed')
  } catch (err) {
    toastError(err)
  }
}
</script>

<template>
  <SectionCard title="Penyesuaian benefit" description="Menggantikan nilai dari plan dan add-on untuk company ini.">
    <template #actions>
      <UButton size="sm" variant="outline" icon="i-lucide-plus" @click="openForm()">Tambah</UButton>
    </template>
    <p v-if="!items.length" class="text-sm text-muted">Tidak ada penyesuaian.</p>
    <ul v-else class="divide-y divide-default text-sm">
      <li v-for="o in items" :key="o.benefit_id" class="flex flex-wrap items-center justify-between gap-2 py-2">
        <div class="min-w-0">
          <p class="text-highlighted">{{ o.name }}: {{ benefitValueLabel(o.value) }} <UBadge v-if="!o.active" size="sm" color="neutral" variant="subtle">Berakhir</UBadge></p>
          <p class="text-muted">{{ o.reason }}<template v-if="o.expires_at"> · sampai {{ formatDate(o.expires_at) }}</template></p>
        </div>
        <div class="flex gap-1">
          <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-pencil" :aria-label="`Ubah penyesuaian ${o.name}`" @click="openForm(o)" />
          <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-trash-2" :aria-label="`Lepas penyesuaian ${o.name}`" @click="remove(o)" />
        </div>
      </li>
    </ul>

    <UModal v-model:open="open" :title="editing ? 'Ubah penyesuaian' : 'Tambah penyesuaian'">
      <template #body>
        <UForm :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField label="Benefit" name="code" required>
            <USelectMenu v-model="state.code" :items="benefits.map(b => ({ label: b.name, value: b.code, description: b.code }))" value-key="value" :disabled="editing" placeholder="Pilih benefit" class="w-full" />
          </UFormField>
          <template v-if="benefit">
            <URadioGroup v-if="benefit.value_type === 'boolean'" v-model="state.bool" :items="[{ label: 'Ya', value: true }, { label: 'Tidak', value: false }]" />
            <template v-else>
              <UCheckbox v-if="isNumber" v-model="state.unlimited" label="Tak terbatas" />
              <UFormField v-if="!state.unlimited" label="Nilai" name="text">
                <UInput v-model="state.text" :inputmode="isNumber ? 'decimal' : 'text'" class="w-full" />
              </UFormField>
            </template>
          </template>
          <UFormField label="Alasan" name="reason" required>
            <UInput v-model="state.reason" maxlength="500" class="w-full" />
          </UFormField>
          <UFormField label="Berlaku sampai" name="expires" help="Kosong = tanpa batas waktu.">
            <UInput v-model="state.expires" type="date" class="w-full" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="open = false">Batal</UButton>
            <UButton type="submit" :loading="saving">Simpan</UButton>
          </div>
        </UForm>
      </template>
    </UModal>
  </SectionCard>
</template>
