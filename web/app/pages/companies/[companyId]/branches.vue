<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { FormError, FormSubmitEvent, TableColumn } from '@nuxt/ui'
import type { BranchResponse } from '~/types/api'

const { t } = useI18n()
const ctx = useCompanyContext()
const route = useRoute()
const api = useApi()
const toast = useToast()
const { toastError, fieldErrors } = useApiError()
const { confirm } = useConfirm()
const formRef = useTemplateRef('formRef')
const perms = useCompanyPermissions()

const status = ref<string | undefined>(undefined)
const list = useListQuery<BranchResponse>(
  () => (ctx.canAccess.value ? `/api/v1/companies/${ctx.companyId.value}/branches` : null),
  { filters: { status }, syncUrl: true },
)
const base = computed(() => `/companies/${ctx.companyId.value}/branches`)

// ── Form buat / ubah (modal yang sama) ──
const showForm = ref(route.query.add === '1')
const editing = ref<BranchResponse | null>(null)
const saving = ref(false)
const state = reactive({ name: '', code: '', active: true })

function openCreate() {
  editing.value = null
  Object.assign(state, { name: '', code: '', active: true })
  showForm.value = true
}

function openEdit(b: BranchResponse) {
  editing.value = b
  Object.assign(state, { name: b.name, code: b.code, active: b.status === 'active' })
  showForm.value = true
}

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('page.companyBranches.validation.nameRequired') })
  if (!s.code.trim()) errors.push({ name: 'code', message: t('page.companyBranches.validation.codeRequired') })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  const body = { name: e.data.name.trim(), code: e.data.code.trim(), status: e.data.active ? 'active' : 'inactive' }
  try {
    if (editing.value) await api.patch(`/api/v1/branches/${editing.value.id}`, body)
    else await api.post(`/api/v1/companies/${ctx.companyId.value}/branches`, body)
    toast.add({ title: editing.value ? t('page.companyBranches.toast.updated') : t('page.companyBranches.toast.created'), color: 'success' })
    showForm.value = false
    list.reload()
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('page.companyBranches.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function remove(b: BranchResponse) {
  const ok = await confirm({
    title: t('page.companyBranches.confirm.deleteTitle', { name: b.name }),
    description: t('page.companyBranches.confirm.deleteDescription'),
    confirmLabel: t('page.companyBranches.confirm.deleteLabel'),
    danger: true,
    typeToConfirm: b.code,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/branches/${b.id}`)
    toast.add({ title: t('page.companyBranches.toast.deleted'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns = computed<TableColumn<BranchResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: t('page.companyBranches.columns.branch'),
    cell: ({ row }) => h('div', [
      h('p', { class: 'font-medium text-highlighted' }, row.original.name),
      h('p', { class: 'font-mono text-xs text-muted' }, row.original.code),
    ]),
  },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  { accessorKey: 'created_at', header: t('common.createdAt'), cell: ({ row }) => h('span', { class: 'text-muted' }, formatDate(row.original.created_at)) },
  {
    id: 'actions',
    cell: ({ row }) => perms.canInBranch('branch.manage', row.original.id) && h('div', { class: 'text-right' }, h(UDropdownMenu, {
      content: { align: 'end' },
      items: [
        [{ label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openEdit(row.original) }],
        [{ label: t('common.delete'), icon: 'i-lucide-trash-2', color: 'error', onSelect: () => remove(row.original) }],
      ],
    }, () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') }))),
  },
])
</script>

<template>
  <CompanyPage :title="t('nav.branches')" :section="{ label: t('nav.branches'), to: base }">
    <template #actions>
      <UButton v-if="perms.can('branch.manage')" icon="i-lucide-plus" @click="openCreate">{{ t('page.companyBranches.add') }}</UButton>
    </template>

    <template #description>
      <p class="text-sm text-muted">{{ t('page.companyBranches.description') }}</p>
    </template>

    <div class="flex flex-wrap items-center gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.companyBranches.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="status" :items="statusOptions(['active', 'inactive'])" :placeholder="t('status.all')" class="w-40" />
    </div>

    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value"
      :actions="[{ label: t('common.retry'), color: 'neutral', variant: 'outline', onClick: list.reload }]" />

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty
          icon="i-lucide-git-branch"
          :title="list.search.value || status ? t('page.companyBranches.empty.noMatch') : t('page.companyBranches.empty.none')"
          :description="list.search.value || status ? t('page.companyBranches.empty.noMatchHint') : t('page.companyBranches.empty.noneHint')"
          :actions="list.search.value || status || !perms.can('branch.manage') ? [] : [{ label: t('page.companyBranches.add'), icon: 'i-lucide-plus', onClick: openCreate }]"
          variant="naked"
        />
      </template>
    </UTable>

    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="showForm" :title="editing ? t('page.companyBranches.form.editTitle') : t('page.companyBranches.add')">
      <template #body>
        <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField :label="t('common.name')" name="name" required>
            <UInput v-model="state.name" :placeholder="t('page.companyBranches.form.namePlaceholder')" class="w-full" autofocus />
          </UFormField>
          <UFormField :label="t('common.code')" name="code" required :help="t('page.companyBranches.form.codeHelp')">
            <UInput v-model="state.code" placeholder="JKT-S" class="w-full" />
          </UFormField>
          <USwitch v-model="state.active" :label="t('status.active')" :description="t('page.companyBranches.form.activeHelp')" />
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="showForm = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="saving">{{ editing ? t('common.save') : t('common.add') }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>
  </CompanyPage>
</template>
