<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { CompanyResponse } from '~/types/api'

const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ created: [company: CompanyResponse] }>()

const { t } = useI18n()
const api = useApi()
const { toastError, fieldErrors } = useApiError()
const form = useTemplateRef('form')

const state = reactive({ name: '', slug: '' })
const slugTouched = ref(false)
const saving = ref(false)

// Slug mengikuti nama sampai user mengubahnya sendiri.
watch(() => state.name, (name) => {
  if (!slugTouched.value) state.slug = slugify(name)
})
watch(open, (v) => {
  if (v) {
    state.name = ''
    state.slug = ''
    slugTouched.value = false
  }
})

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('common.nameRequired') })
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(s.slug)) errors.push({ name: 'slug', message: t('companyCreateModal.validation.slug') })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const res = await api.post<CompanyResponse>('/api/v1/companies', { name: e.data.name.trim(), slug: e.data.slug })
    open.value = false
    emit('created', res.data)
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) form.value?.setErrors(fields)
    else toastError(err, t('companyCreateModal.toast.createFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="t('companyCreateModal.title')" :description="t('companyCreateModal.description')">
    <template #body>
      <UForm ref="form" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('companyCreateModal.fields.name.label')" name="name" required>
          <UInput v-model="state.name" :placeholder="t('companyCreateModal.fields.name.placeholder')" class="w-full" autofocus />
        </UFormField>
        <UFormField label="Slug" name="slug" required :help="t('companyCreateModal.fields.slug.help')">
          <UInput v-model="state.slug" :placeholder="t('companyCreateModal.fields.slug.placeholder')" class="w-full" @update:model-value="slugTouched = true" />
        </UFormField>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ t('companyCreateModal.submit') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
