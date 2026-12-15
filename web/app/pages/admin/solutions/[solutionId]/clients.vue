<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, FormError, FormSubmitEvent, TableColumn } from '@nuxt/ui'
import { SERVICE_SCOPES, type SolutionClientResponse, type SolutionClientWithSecretResponse } from '~/types/api'
import SecretModal from '~/components/organisms/SecretModal.vue'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const api = useApi()
const toast = useToast()
const overlay = useOverlay()
const secretModal = overlay.create(SecretModal)
const { toastError, fieldErrors } = useApiError()
const { confirm } = useConfirm()
const { t } = useI18n()
const formRef = useTemplateRef('formRef')

const status = ref<string | undefined>('active')
const list = useListQuery<SolutionClientResponse>(
  () => `/api/v1/solutions/${ctx.solutionId.value}/clients`,
  { filters: { status }, syncUrl: true },
)

// Kunci terjemahan deskripsi scope (page.adminSolutionClients.scopes.*).
const SCOPE_HELP: Record<string, string> = {
  'users:read': 'usersRead',
  'users:write': 'usersWrite',
  'org:read': 'orgRead',
  'org:write': 'orgWrite',
  'authz:check': 'authzCheck',
  'roles:write': 'rolesWrite',
  'entitlements:read': 'entitlementsRead',
  'usage:write': 'usageWrite',
  'catalog:sync': 'catalogSync',
  'events:read': 'eventsRead',
  'license:read': 'licenseRead',
  'org:import': 'orgImport',
}
// value bertipe string (bukan literal SERVICE_SCOPES) agar cocok dengan state.scopes: scope client
// dari API bisa saja di luar daftar ini dan tidak boleh hilang saat diubah.
const scopeItems = computed(() => SERVICE_SCOPES.map(s => ({
  label: s,
  value: s as string,
  description: SCOPE_HELP[s] ? t(`page.adminSolutionClients.scopes.${SCOPE_HELP[s]}`) : undefined,
})))

// ── Buat / ubah ──
const showForm = ref(false)
const editing = ref<SolutionClientResponse | null>(null)
const saving = ref(false)
const state = reactive<{ name: string; scopes: string[] }>({ name: '', scopes: [] })

function openCreate() {
  editing.value = null
  Object.assign(state, { name: '', scopes: [] })
  showForm.value = true
}
function openEdit(c: SolutionClientResponse) {
  editing.value = c
  Object.assign(state, { name: c.name, scopes: [...c.scopes] })
  showForm.value = true
}

function validate(s: typeof state): FormError[] {
  return s.name.trim() ? [] : [{ name: 'name', message: t('common.nameRequired') }]
}

function revealSecret(c: SolutionClientWithSecretResponse, title: string) {
  secretModal.open({ title, clientId: c.client_id, secret: c.client_secret })
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const body = { name: e.data.name.trim(), scopes: e.data.scopes }
    if (editing.value) {
      await api.patch(`/api/v1/solution-clients/${editing.value.id}`, body)
      toast.add({ title: t('page.adminSolutionClients.toast.updated'), description: t('page.adminSolutionClients.toast.updatedDescription'), color: 'success' })
    } else {
      const res = await api.post<SolutionClientWithSecretResponse>(`/api/v1/solutions/${ctx.solutionId.value}/clients`, body)
      revealSecret(res.data, t('page.adminSolutionClients.toast.created'))
    }
    showForm.value = false
    list.reload()
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('page.adminSolutionClients.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function rotate(c: SolutionClientResponse) {
  const ok = await confirm({
    title: t('page.adminSolutionClients.confirm.rotateTitle', { name: c.name }),
    description: t('page.adminSolutionClients.confirm.rotateDescription'),
    confirmLabel: t('page.adminSolutionClients.actions.rotate'),
  })
  if (!ok) return
  try {
    const res = await api.post<SolutionClientWithSecretResponse>(`/api/v1/solution-clients/${c.id}/rotate-secret`)
    revealSecret(res.data, t('page.adminSolutionClients.toast.newSecret'))
  } catch (err) {
    toastError(err)
  }
}

async function revoke(c: SolutionClientResponse) {
  const ok = await confirm({
    title: t('page.adminSolutionClients.confirm.revokeTitle', { name: c.name }),
    description: t('page.adminSolutionClients.confirm.revokeDescription'),
    confirmLabel: t('page.adminSolutionClients.actions.revoke'),
    danger: true,
    typeToConfirm: c.name,
  })
  if (!ok) return
  try {
    await api.post(`/api/v1/solution-clients/${c.id}/revoke`)
    toast.add({ title: t('page.adminSolutionClients.toast.revoked'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

function rowActions(c: SolutionClientResponse): DropdownMenuItem[][] {
  if (c.status !== 'active') return [[{ label: t('page.adminSolutionClients.actions.alreadyRevoked'), disabled: true }]]
  return [
    [
      { label: t('page.adminSolutionClients.actions.edit'), icon: 'i-lucide-pencil', onSelect: () => openEdit(c) },
      { label: t('page.adminSolutionClients.actions.rotate'), icon: 'i-lucide-rotate-cw', onSelect: () => rotate(c) },
    ],
    [{ label: t('page.adminSolutionClients.actions.revoke'), icon: 'i-lucide-ban', color: 'error', onSelect: () => revoke(c) }],
  ]
}

const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')
const CopyText = resolveComponent('CopyText')

const columns = computed<TableColumn<SolutionClientResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: t('page.adminSolutionClients.columns.client'),
    cell: ({ row }) => h('div', { class: 'min-w-0' }, [
      h('p', { class: 'font-medium text-highlighted' }, row.original.name),
      h(CopyText, { value: row.original.client_id, mono: true, class: 'text-muted' }),
    ]),
  },
  {
    accessorKey: 'scopes',
    header: t('page.adminSolutionClients.columns.scope'),
    cell: ({ row }) => h('div', { class: 'flex max-w-md flex-wrap gap-1' }, row.original.scopes.length
      ? row.original.scopes.map(s => h(UBadge, { size: 'xs', color: 'neutral', variant: 'outline' }, () => s))
      : [h('span', { class: 'text-xs text-dimmed' }, t('page.adminSolutionClients.columns.noScope'))]),
  },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    accessorKey: 'last_used_at',
    header: t('page.adminSolutionClients.columns.lastUsed'),
    cell: ({ row }) => h('span', { class: 'text-muted' }, row.original.last_used_at ? formatRelative(row.original.last_used_at) : t('page.adminSolutionClients.columns.never')),
  },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') }))),
  },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionClients.title')" :trail="[{ label: t('page.adminSolutionClients.title') }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openCreate">{{ t('page.adminSolutionClients.create') }}</UButton>
    </template>

    <template #description>
      <i18n-t scope="global" keypath="page.adminSolutionClients.description" tag="p" class="text-sm text-muted">
        <template #grant><span class="font-mono">client_credentials</span></template>
        <template #name>{{ ctx.solution.value?.name ?? 'solution' }}</template>
        <template #endpoint><span class="font-mono">POST /api/v1/oauth/token</span></template>
      </i18n-t>
    </template>

    <div class="flex flex-wrap items-center gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.adminSolutionClients.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="status" :items="statusOptions(['active', 'revoked'])" :placeholder="t('status.all')" class="w-40" />
    </div>

    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty
          icon="i-lucide-plug"
          :title="t('page.adminSolutionClients.empty.title')"
          :description="t('page.adminSolutionClients.empty.description')"
          :actions="[{ label: t('page.adminSolutionClients.create'), icon: 'i-lucide-plus', onClick: openCreate }]"
          variant="naked"
        />
      </template>
    </UTable>

    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="showForm" :title="editing ? t('page.adminSolutionClients.form.editTitle') : t('page.adminSolutionClients.create')">
      <template #body>
        <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField :label="t('common.name')" name="name" required :help="t('page.adminSolutionClients.form.nameHelp')">
            <UInput v-model="state.name" class="w-full" autofocus />
          </UFormField>
          <UFormField :label="t('page.adminSolutionClients.form.scopesLabel')" name="scopes" :help="t('page.adminSolutionClients.form.scopesHelp')">
            <USelectMenu v-model="state.scopes" :items="scopeItems" value-key="value" multiple :placeholder="t('page.adminSolutionClients.form.scopesPlaceholder')" class="w-full" />
          </UFormField>
          <UAlert
            v-if="state.scopes.includes('org:import')"
            color="warning"
            variant="subtle"
            icon="i-lucide-triangle-alert"
            :title="t('page.adminSolutionClients.form.importTitle')"
            :description="t('page.adminSolutionClients.form.importDescription')"
          />
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="showForm = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="saving">{{ editing ? t('common.save') : t('page.adminSolutionClients.create') }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>
  </SolutionPage>
</template>
