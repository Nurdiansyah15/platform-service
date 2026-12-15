<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { PermissionGroupResponse } from '~/types/api'

// Modal buat / ubah permission group manual (platform admin). Group hasil sync tidak lewat sini.
// Induk: grup aktif lain (bukan diri sendiri / turunannya) yang masih menyisakan tingkat.
const props = defineProps<{ solutionId: string; group?: PermissionGroupResponse | null; groups: PermissionGroupResponse[] }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [group: PermissionGroupResponse] }>()

const { t } = useI18n()
const api = useApi()
const { toastError, fieldErrors } = useApiError()
const formRef = useTemplateRef('formRef')

const state = reactive({
  code: '', name: '', description: '', sort_order: undefined as number | undefined, parent: undefined as string | undefined,
})
const codeTouched = ref(false)
const saving = ref(false)
const isEdit = computed(() => !!props.group)

watch(open, (v) => {
  if (!v) return
  codeTouched.value = false
  Object.assign(state, {
    code: props.group?.code ?? '',
    name: props.group?.name ?? '',
    description: props.group?.description ?? '',
    sort_order: props.group?.sort_order,
    parent: props.group?.parent ?? undefined,
  })
})

const parentItems = computed(() => {
  const blocked = props.group ? groupDescendantIds(props.groups, props.group.id) : new Set<string>()
  return [
    { label: t('permissionGroupFormModal.noParent'), value: undefined as string | undefined },
    ...orderGroupTree(props.groups)
      .filter(({ group: g, depth }) => !blocked.has(g.id) && depth < GROUP_MAX_DEPTH - 1
        && (g.status === 'active' || g.code === props.group?.parent))
      .map(({ group: g, path }) => ({ label: path, value: g.code as string | undefined })),
  ]
})
watch(() => state.name, (name) => {
  if (!isEdit.value && !codeTouched.value) state.code = codify(name)
})

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('common.nameRequired') })
  if (!isEdit.value && !/^[a-z][a-z0-9_-]*$/.test(s.code)) {
    errors.push({ name: 'code', message: t('permissionGroupFormModal.validation.code') })
  }
  if (s.sort_order !== undefined && s.sort_order !== null && s.sort_order < 0) {
    errors.push({ name: 'sort_order', message: t('permissionGroupFormModal.validation.sortOrder') })
  }
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const sortOrder = typeof e.data.sort_order === 'number' ? e.data.sort_order : undefined
    const saved = props.group
      ? (await api.patch<PermissionGroupResponse>(`/api/v1/permission-groups/${props.group.id}`, {
          name: e.data.name.trim(), description: e.data.description.trim(), sort_order: sortOrder, parent: e.data.parent ?? '',
        })).data
      : (await api.post<PermissionGroupResponse>(`/api/v1/solutions/${props.solutionId}/permission-groups`, {
          code: e.data.code, name: e.data.name.trim(), description: e.data.description.trim() || null, sort_order: sortOrder,
          parent: e.data.parent,
        })).data
    open.value = false
    emit('saved', saved)
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('permissionGroupFormModal.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="isEdit ? t('permissionGroupFormModal.editTitle') : t('permissionGroupFormModal.createTitle')" :description="t('permissionGroupFormModal.description')">
    <template #body>
      <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="state.name" :placeholder="t('permissionGroupFormModal.fields.name.placeholder')" class="w-full" autofocus />
        </UFormField>
        <UFormField :label="t('common.code')" name="code" :required="!isEdit" :help="isEdit ? t('common.codeImmutable') : t('permissionGroupFormModal.fields.code.help')">
          <UInput v-model="state.code" :disabled="isEdit" placeholder="report" class="w-full font-mono" @update:model-value="codeTouched = true" />
        </UFormField>
        <UFormField :label="t('permissionGroupFormModal.fields.parent.label')" name="parent" :help="t('permissionGroupFormModal.fields.parent.help', { max: GROUP_MAX_DEPTH })">
          <USelect v-model="state.parent" :items="parentItems" :placeholder="t('permissionGroupFormModal.noParent')" class="w-full" />
        </UFormField>
        <UFormField :label="t('common.description')" name="description">
          <UTextarea v-model="state.description" :rows="2" :placeholder="t('common.optional')" class="w-full" />
        </UFormField>
        <UFormField :label="t('permissionGroupFormModal.fields.sortOrder.label')" name="sort_order" :help="isEdit ? t('permissionGroupFormModal.fields.sortOrder.helpEdit') : t('permissionGroupFormModal.fields.sortOrder.helpCreate')">
          <UInputNumber v-model="state.sort_order" :min="0" class="w-40" />
        </UFormField>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton type="submit" :loading="saving">{{ isEdit ? t('common.save') : t('permissionGroupFormModal.createTitle') }}</UButton>
        </div>
      </UForm>
    </template>
  </UModal>
</template>
