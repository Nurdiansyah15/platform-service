<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { UserResponse } from '~/types/api'

const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ created: [user: UserResponse] }>()

const { t } = useI18n()
const api = useApi()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({ name: '', email: '', phone: '', username: '', password: '', admin: false })
const showPassword = ref(false)
const saving = ref(false)

watch(open, (v) => {
  if (v) Object.assign(state, { name: '', email: '', phone: '', username: '', password: '', admin: false })
})

function generate() {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789'
  const buf = new Uint32Array(14)
  crypto.getRandomValues(buf)
  state.password = Array.from(buf, n => chars[n % chars.length]).join('') + '-a' + (buf[0]! % 8 + 2)
  showPassword.value = true
}

const policy = usePasswordPolicy()

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('common.nameRequired') })
  errors.push(...validateIdentifiers(s))
  const weak = s.password ? policy.check(s.password) : ''
  if (weak) errors.push({ name: 'password', message: weak })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const res = await api.post<UserResponse>('/api/v1/users', {
      name: e.data.name.trim(),
      ...filledIdentifiers(e.data),
      password: e.data.password || undefined,
      is_platform_admin: e.data.admin,
    })
    open.value = false
    emit('created', res.data)
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('userCreateModal.toast.createFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="t('userCreateModal.title')" :description="t('userCreateModal.description')">
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="state.name" :placeholder="t('userCreateModal.fields.name.placeholder')" class="w-full" autofocus />
        </UFormField>
        <IdentifierFields :state="state" />
        <UFormField :label="t('userCreateModal.fields.password.label')" name="password" :help="t('userCreateModal.fields.password.help')">
          <UFieldGroup class="w-full">
            <UInput v-model="state.password" :type="showPassword ? 'text' : 'password'" class="flex-1" :placeholder="t('userCreateModal.fields.password.placeholder', { n: policy.policy.value.min_length })" />
            <UButton color="neutral" variant="outline" :icon="showPassword ? 'i-lucide-eye-off' : 'i-lucide-eye'" :aria-label="t('userCreateModal.showPassword')" @click="showPassword = !showPassword" />
            <UButton color="neutral" variant="outline" icon="i-lucide-wand-sparkles" @click="generate">{{ t('userCreateModal.generate') }}</UButton>
          </UFieldGroup>
        </UFormField>
        <USwitch v-model="state.admin" label="Platform admin" :description="t('userCreateModal.adminHelp')" />
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ t('userCreateModal.title') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
