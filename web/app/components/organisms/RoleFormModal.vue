<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { RolePermissionResponse, RoleResponse } from '~/types/api'

// Modal buat / ubah role. Saat membuat, permission bisa disalin dari role lain (templates).
const props = defineProps<{
  /** Endpoint POST pembuatan role. */
  createPath: string
  /** Endpoint PATCH untuk role yang diubah. */
  updatePath?: (roleId: string) => string
  /** Endpoint PUT permission untuk role baru (dipakai saat menyalin permission). */
  permissionsPath?: (roleId: string) => string
  role?: RoleResponse | null
  templates?: RoleResponse[]
}>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [role: RoleResponse] }>()

const { t } = useI18n()
const api = useApi()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({ name: '', code: '', description: '', template: undefined as string | undefined })
const codeTouched = ref(false)
const saving = ref(false)
const isEdit = computed(() => !!props.role)

watch(open, (v) => {
  if (!v) return
  codeTouched.value = false
  Object.assign(state, {
    name: props.role?.name ?? '',
    code: props.role?.code ?? '',
    description: props.role?.description ?? '',
    template: undefined,
  })
})
watch(() => state.name, (name) => {
  if (!isEdit.value && !codeTouched.value) state.code = codify(name)
})

const templateItems = computed(() => (props.templates ?? []).map(r => ({
  label: r.name, value: r.id, description: t('roleFormModal.permissionCount', { n: r.permission_count }, r.permission_count),
})))

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('common.nameRequired') })
  if (!isEdit.value && !/^[a-z][a-z0-9_]*$/.test(s.code)) {
    errors.push({ name: 'code', message: t('roleFormModal.validation.code') })
  }
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    let saved: RoleResponse
    if (props.role && props.updatePath) {
      saved = (await api.patch<RoleResponse>(props.updatePath(props.role.id), {
        name: e.data.name.trim(), description: e.data.description.trim(),
      })).data
    } else {
      saved = (await api.post<RoleResponse>(props.createPath, {
        code: e.data.code, name: e.data.name.trim(), description: e.data.description.trim() || null,
      })).data
      if (e.data.template && props.permissionsPath) {
        const perms = (await api.get<RolePermissionResponse[]>(`/api/v1/roles/${e.data.template}/permissions`)).data
        if (perms.length) {
          await api.put(props.permissionsPath(saved.id), { permissions: perms.map(p => ({ code: p.code, scope_type: p.scope_type })) })
        }
      }
    }
    open.value = false
    emit('saved', saved)
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('roleFormModal.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="isEdit ? t('roleFormModal.editTitle') : t('roleFormModal.createTitle')">
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="state.name" :placeholder="t('roleFormModal.fields.name.placeholder')" class="w-full" autofocus />
        </UFormField>
        <UFormField :label="t('common.code')" name="code" :required="!isEdit" :help="isEdit ? t('common.codeImmutable') : t('roleFormModal.fields.code.help')">
          <UInput v-model="state.code" :disabled="isEdit" :placeholder="t('roleFormModal.fields.code.placeholder')" class="w-full font-mono" @update:model-value="codeTouched = true" />
        </UFormField>
        <UFormField :label="t('common.description')" name="description">
          <UTextarea v-model="state.description" :rows="2" :placeholder="t('common.optional')" class="w-full" />
        </UFormField>
        <UFormField v-if="!isEdit && templateItems.length" :label="t('roleFormModal.fields.template.label')" :help="t('roleFormModal.fields.template.help')">
          <USelectMenu v-model="state.template" :items="templateItems" value-key="value" :placeholder="t('roleFormModal.fields.template.placeholder')" class="w-full" />
        </UFormField>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? t('common.save') : t('roleFormModal.createTitle') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
