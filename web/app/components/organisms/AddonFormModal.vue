<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { AddonResponse } from '~/types/api'

// Modal buat / ubah add-on (platform admin).
const props = defineProps<{ solutionId: string; addon?: AddonResponse | null }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [] }>()

const api = useApi()
const toast = useToast()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({
  code: '', name: '', description: '', price: '0', currency: 'IDR', billing_cycle: 'monthly' as AddonResponse['billing_cycle'], is_active: true,
})
const codeTouched = ref(false)
const saving = ref(false)
const isEdit = computed(() => !!props.addon)

watch(open, (v) => {
  if (!v) return
  codeTouched.value = false
  const a = props.addon
  Object.assign(state, {
    code: a?.code ?? '', name: a?.name ?? '', description: a?.description ?? '', price: a?.price ?? '0',
    currency: a?.currency ?? 'IDR', billing_cycle: a?.billing_cycle ?? 'monthly', is_active: a?.is_active ?? true,
  })
})
watch(() => state.name, (name) => {
  if (!isEdit.value && !codeTouched.value) state.code = slugify(name)
})

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: 'Nama wajib diisi' })
  if (!isEdit.value && !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(s.code)) errors.push({ name: 'code', message: 'Huruf kecil, angka, dan tanda hubung' })
  if (!/^\d{1,16}(\.\d{1,2})?$/.test(s.price)) errors.push({ name: 'price', message: 'Angka, maks 2 desimal' })
  if (!/^[A-Za-z]{3}$/.test(s.currency)) errors.push({ name: 'currency', message: 'Kode tiga huruf, mis. IDR' })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  const { code, ...rest } = e.data
  const body = { ...rest, name: rest.name.trim(), description: rest.description.trim(), currency: rest.currency.toUpperCase() }
  try {
    if (props.addon) await api.patch(`/api/v1/addons/${props.addon.id}`, body)
    else await api.post(`/api/v1/solutions/${props.solutionId}/addons`, { ...body, code })
    toast.add({ title: props.addon ? 'Add-on diperbarui' : 'Add-on dibuat', color: 'success' })
    open.value = false
    emit('saved')
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, 'Gagal menyimpan add-on')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="isEdit ? 'Ubah add-on' : 'Buat add-on'" description="Tambahan di atas plan. Harga hanya informasi katalog.">
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField label="Nama" name="name" required>
          <UInput v-model="state.name" class="w-full" autofocus />
        </UFormField>
        <UFormField label="Kode" name="code" :required="!isEdit" :help="isEdit ? 'Kode tidak bisa diubah.' : undefined">
          <UInput v-model="state.code" :disabled="isEdit" class="w-full font-mono" @update:model-value="codeTouched = true" />
        </UFormField>
        <UFormField label="Deskripsi" name="description">
          <UTextarea v-model="state.description" :rows="2" placeholder="Opsional" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-3">
          <UFormField label="Harga" name="price">
            <UInput v-model="state.price" inputmode="decimal" class="w-full" />
          </UFormField>
          <UFormField label="Mata uang" name="currency">
            <UInput v-model="state.currency" maxlength="3" class="w-full uppercase" />
          </UFormField>
          <UFormField label="Siklus" name="billing_cycle">
            <USelect v-model="state.billing_cycle" :items="[{ label: 'Bulanan', value: 'monthly' }, { label: 'Tahunan', value: 'yearly' }]" class="w-full" />
          </UFormField>
        </div>
        <USwitch v-model="state.is_active" label="Aktif" description="Dapat dipasang ke langganan." />
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">Batal</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? 'Simpan' : 'Buat add-on' }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
