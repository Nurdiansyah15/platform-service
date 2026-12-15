<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { PermissionGroupResponse, PermissionResponse, ScopeTypeResponse } from '~/types/api'

// Modal buat / ubah permission manual (platform admin). Permission hasil sync tidak lewat sini.
const props = defineProps<{
  solutionId: string
  permission?: PermissionResponse | null
  groups: PermissionGroupResponse[]
  scopeTypes: ScopeTypeResponse[]
}>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [permission: PermissionResponse] }>()

const { t } = useI18n()
const api = useApi()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({ code: '', name: '', description: '', group: undefined as string | undefined, allowedScopes: [] as string[] })
const saving = ref(false)
const isEdit = computed(() => !!props.permission)

watch(open, (v) => {
  if (!v) return
  Object.assign(state, {
    code: props.permission?.code ?? '',
    name: props.permission?.name ?? '',
    description: props.permission?.description ?? '',
    group: props.permission?.group?.code,
    allowedScopes: [...(props.permission?.allowed_scopes ?? [])],
  })
})

const groupItems = computed(() => [
  { label: t('permissionFormModal.noGroup'), value: undefined as string | undefined },
  ...orderGroupTree(props.groups)
    .filter(({ group: g }) => g.status === 'active' || g.code === props.permission?.group?.code)
    .map(({ group: g, path }) => ({ label: path, value: g.code as string | undefined, description: g.description ?? undefined })),
])

const SCOPE_LABEL: Record<string, string> = { company: 'permissionFormModal.scope.company', branch: 'permissionFormModal.scope.branch' }
const scopeItems = computed(() => props.scopeTypes
  .filter(s => s.status === 'active' || props.permission?.allowed_scopes.includes(s.code))
  .map(s => ({ label: SCOPE_LABEL[s.code] ? t(SCOPE_LABEL[s.code]!) : s.name, value: s.code })))

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('common.nameRequired') })
  if (!isEdit.value && !/^[a-z][a-z0-9_-]*([.:][a-z0-9_-]+)*$/.test(s.code)) {
    errors.push({ name: 'code', message: t('permissionFormModal.validation.code') })
  }
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const body = {
      name: e.data.name.trim(),
      description: e.data.description.trim(),
      group: e.data.group ?? '',
      allowed_scopes: e.data.allowedScopes,
    }
    const saved = props.permission
      ? (await api.patch<PermissionResponse>(`/api/v1/permissions/${props.permission.id}`, body)).data
      : (await api.post<PermissionResponse>(`/api/v1/solutions/${props.solutionId}/permissions`, {
          ...body, code: e.data.code, description: body.description || null, group: e.data.group ?? null,
        })).data
    open.value = false
    emit('saved', saved)
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('permissionFormModal.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="isEdit ? t('permissionFormModal.editTitle') : t('permissionFormModal.createTitle')" :description="t('permissionFormModal.description')">
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="state.name" :placeholder="t('permissionFormModal.fields.name.placeholder')" class="w-full" autofocus />
        </UFormField>
        <UFormField
          :label="t('common.code')"
          name="code"
          :required="!isEdit"
          :help="isEdit ? t('common.codeImmutable') : t('permissionFormModal.fields.code.help')"
        >
          <UInput v-model="state.code" :disabled="isEdit" placeholder="report.export" class="w-full font-mono" />
        </UFormField>
        <UFormField :label="t('common.description')" name="description">
          <UTextarea v-model="state.description" :rows="2" :placeholder="t('common.optional')" class="w-full" />
        </UFormField>
        <UFormField :label="t('permissionFormModal.fields.group.label')" name="group">
          <USelectMenu v-model="state.group" :items="groupItems" value-key="value" :placeholder="t('permissionFormModal.noGroup')" class="w-full" />
        </UFormField>
        <UFormField :label="t('permissionFormModal.fields.allowedScopes.label')" name="allowed_scopes" :help="t('permissionFormModal.fields.allowedScopes.help')">
          <USelectMenu v-model="state.allowedScopes" :items="scopeItems" value-key="value" multiple :placeholder="t('permissionFormModal.fields.allowedScopes.placeholder')" class="w-full" />
        </UFormField>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? t('common.save') : t('permissionFormModal.createTitle') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
