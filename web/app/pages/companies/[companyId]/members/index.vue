<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, FormError, TableColumn } from '@nuxt/ui'
import type { ActivationResponse, CompanyMemberResponse, MemberActivationResponse, MemberCandidate, MemberStatus, RoleResponse } from '~/types/api'

const ctx = useCompanyContext()
const route = useRoute()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()
const auth = useAuthStore()
const perms = useCompanyPermissions()
const { t } = useI18n()

const status = ref<string | undefined>(undefined)
const list = useListQuery<CompanyMemberResponse>(
  () => (ctx.canAccess.value ? `/api/v1/companies/${ctx.companyId.value}/members` : null),
  { filters: { status }, syncUrl: true },
)
const base = computed(() => `/companies/${ctx.companyId.value}/members`)

// ── Tambah anggota: user terdaftar, atau akun baru ──
const showAdd = ref(route.query.add === '1')
const addMode = ref<'existing' | 'new'>('existing')
const candidate = ref<MemberCandidate | undefined>()
const addStatus = ref<'active' | 'invited'>('active')
const newUser = reactive({ name: '', email: '', phone: '', username: '', password: '' })
const makeAdmin = ref(false)
const adding = ref(false)

// Role company_admin hanya bisa diberikan oleh pemegang seluruh permission platform.
const canGrantAdmin = computed(() => perms.isCompanyAdmin.value)

watch(showAdd, (v) => {
  if (v) {
    addMode.value = 'existing'
    candidate.value = undefined
    addStatus.value = 'active'
    Object.assign(newUser, { name: '', email: '', phone: '', username: '', password: '' })
    makeAdmin.value = false
  }
})

const policy = usePasswordPolicy()

function validateNewUser(): FormError[] {
  const errors: FormError[] = []
  if (!newUser.name.trim()) errors.push({ name: 'name', message: t('page.companyMembers.validation.nameRequired') })
  errors.push(...validateIdentifiers(newUser))
  const weak = newUser.password ? policy.check(newUser.password) : ''
  if (weak) errors.push({ name: 'password', message: weak })
  return errors
}
const canSubmitAdd = computed(() => addMode.value === 'existing' ? !!candidate.value : !validateNewUser().length)

async function companyAdminRoleId(): Promise<string | undefined> {
  const res = await api.get<RoleResponse[]>(`/api/v1/solutions/${auth.solution?.id}/roles`, { query: { search: 'company_admin', limit: 10 } })
  return res.data.find(r => r.code === 'company_admin')?.id
}

async function addMember() {
  adding.value = true
  const cid = ctx.companyId.value
  try {
    let added: CompanyMemberResponse
    let issued: ActivationResponse | null = null
    if (addMode.value === 'existing') {
      if (!candidate.value) return
      added = (await api.post<CompanyMemberResponse>(`/api/v1/companies/${cid}/members`, { user_id: candidate.value.id, status: auth.isPlatformAdmin ? addStatus.value : 'invited' })).data
    } else {
      const created = (await api.post<MemberActivationResponse>(`/api/v1/companies/${cid}/users`, {
        name: newUser.name.trim(), ...filledIdentifiers(newUser), password: newUser.password || undefined, status: addStatus.value,
      })).data
      added = created
      issued = created.activation
    }
    // Link aktivasi hanya tampil sekali: tampilkan sebelum langkah lain yang bisa gagal.
    if (issued) activation.value = { name: added.name, ...issued }
    if (makeAdmin.value) {
      const roleId = await companyAdminRoleId()
      if (roleId) await api.post(`/api/v1/companies/${cid}/users/${added.user_id}/role-assignments`, { role_id: roleId })
    }
    toast.add({ title: added.status === 'invited' ? t('page.companyMembers.toast.invited', { name: added.name }) : t('page.companyMembers.toast.added', { name: added.name }), description: makeAdmin.value ? t('page.companyMembers.toast.asAdmin') : undefined, color: 'success' })
    showAdd.value = false
    list.reload()
  } catch (err) {
    toastError(err, t('page.companyMembers.toast.addFailed'))
    list.reload()
  } finally {
    adding.value = false
  }
}

// ── Aktivasi & undangan ──
const activation = ref<(ActivationResponse & { name: string }) | null>(null)

async function resend(m: CompanyMemberResponse, delivery?: 'link' | 'email') {
  try {
    const res = (await api.post<MemberActivationResponse>(
      `/api/v1/companies/${ctx.companyId.value}/members/${m.user_id}/invitation/resend`, delivery ? { delivery } : {},
    )).data
    if (res.activation) activation.value = { name: m.name, ...res.activation }
    else toast.add({ title: t('page.companyMembers.toast.invitationRenewed'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

// ── Aksi baris ──
async function setStatus(m: CompanyMemberResponse, next: MemberStatus) {
  try {
    await api.patch(`/api/v1/companies/${ctx.companyId.value}/members/${m.user_id}`, { status: next })
    toast.add({ title: next === 'active' ? t('page.companyMembers.toast.activated') : t('page.companyMembers.toast.statusUpdated'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

async function remove(m: CompanyMemberResponse) {
  const ok = await confirm({
    title: t('page.companyMembers.confirm.removeTitle', { name: m.name }),
    description: t('page.companyMembers.confirm.removeDescription'),
    confirmLabel: t('page.companyMembers.confirm.removeLabel'),
    danger: true,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/companies/${ctx.companyId.value}/members/${m.user_id}`)
    toast.add({ title: t('page.companyMembers.toast.removed', { name: m.name }), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

function rowActions(m: CompanyMemberResponse): DropdownMenuItem[][] {
  const items: DropdownMenuItem[][] = [[{ label: t('page.companyMembers.actions.viewAccess'), icon: 'i-lucide-shield', to: `${base.value}/${m.user_id}` }]]
  if (!perms.can('member.manage')) return items
  const second: DropdownMenuItem[] = []
  const self = m.user_id === auth.user?.id
  if (!m.has_password && (m.status === 'active' || m.status === 'suspended' || m.status === 'invited')) {
    second.push({ label: t('page.companyMembers.actions.createActivationLink'), icon: 'i-lucide-link', onSelect: () => resend(m, 'link') })
    if (m.email) second.push({ label: t('page.companyMembers.actions.sendActivationEmail'), icon: 'i-lucide-mail', onSelect: () => resend(m, 'email') })
  } else if (m.status === 'invited') {
    second.push({ label: t('page.companyMembers.actions.resendInvitation'), icon: 'i-lucide-send', onSelect: () => resend(m) })
  }
  if (m.status === 'suspended' || (auth.isPlatformAdmin && m.status !== 'active')) {
    second.push({ label: t('page.companyMembers.actions.activate'), icon: 'i-lucide-check', onSelect: () => setStatus(m, 'active') })
  }
  if (m.status === 'active' && !self) second.push({ label: t('page.companyMembers.actions.suspend'), icon: 'i-lucide-pause', onSelect: () => setStatus(m, 'suspended') })
  if (m.status !== 'inactive' && !self) second.push({ label: m.status === 'invited' ? t('page.companyMembers.actions.cancelInvitation') : t('page.companyMembers.actions.remove'), icon: 'i-lucide-user-minus', color: 'error', onSelect: () => remove(m) })
  return second.length ? [...items, second] : items
}

const UAvatar = resolveComponent('UAvatar')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns = computed<TableColumn<CompanyMemberResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: t('page.companyMembers.columns.member'),
    cell: ({ row }) => h('div', { class: 'flex items-center gap-3' }, [
      h(UAvatar, { text: initials(row.original.name), size: 'sm' }),
      h('div', { class: 'min-w-0' }, [
        h('p', { class: 'truncate font-medium text-highlighted' }, row.original.name),
        h('p', { class: 'truncate text-xs text-muted' }, identifierOf(row.original)),
      ]),
    ]),
  },
  {
    accessorKey: 'status',
    header: t('common.status'),
    cell: ({ row }) => h('div', { class: 'flex flex-wrap items-center gap-2' }, [
      h(StatusBadge, { status: row.original.status }),
      row.original.status !== 'inactive' && !row.original.has_password ? h('span', { class: 'text-xs text-muted' }, t('page.companyMembers.columns.notActivated')) : null,
      row.original.status === 'invited' && row.original.invitation_expires_at && new Date(row.original.invitation_expires_at) <= new Date()
        ? h('span', { class: 'text-xs text-warning' }, t('page.companyMembers.columns.expired'))
        : null,
    ]),
  },
  {
    accessorKey: 'role_count',
    header: t('page.companyMembers.columns.role'),
    cell: ({ row }) => h('span', { class: row.original.role_count ? 'text-highlighted' : 'text-dimmed' },
      row.original.role_count ? t('page.companyMembers.columns.roleCount', { n: row.original.role_count }, row.original.role_count) : t('page.companyMembers.columns.noRole')),
  },
  { accessorKey: 'joined_at', header: t('page.companyMembers.columns.joined'), cell: ({ row }) => h('span', { class: 'text-muted' }, formatDate(row.original.joined_at)) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions'), onClick: (e: Event) => e.stopPropagation() }))),
  },
])

function onSelect(_e: Event, row: { original: CompanyMemberResponse }) {
  navigateTo(`${base.value}/${row.original.user_id}`)
}
</script>

<template>
  <CompanyPage :title="t('nav.members')" :section="{ label: t('nav.members'), to: base }">
    <template #actions>
      <UButton v-if="perms.can('member.manage')" icon="i-lucide-user-plus" @click="showAdd = true">{{ t('page.companyMembers.actions.add') }}</UButton>
    </template>

    <div class="flex flex-wrap items-center gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.companyMembers.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="status" :items="statusOptions(['active', 'invited', 'suspended', 'inactive'])" :placeholder="t('status.all')" class="w-40" />
    </div>

    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value"
      :actions="[{ label: t('common.retry'), color: 'neutral', variant: 'outline', onClick: list.reload }]" />

    <UTable
      :data="list.items.value"
      :columns="columns"
      :loading="list.loading.value"
      class="rounded-lg border border-default"
      :ui="{ tr: 'cursor-pointer' }"
      @select="onSelect"
    >
      <template #empty>
        <UEmpty
          icon="i-lucide-users"
          :title="list.search.value || status ? t('page.companyMembers.empty.noMatchTitle') : t('page.companyMembers.empty.noneTitle')"
          :description="list.search.value || status ? t('page.companyMembers.empty.noMatchDescription') : t('page.companyMembers.empty.noneDescription')"
          variant="naked"
        />
      </template>
    </UTable>

    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="showAdd" :title="t('page.companyMembers.addModal.title')" :description="t('page.companyMembers.addModal.description')">
      <template #body>
        <div class="space-y-4">
          <UTabs
            v-model="addMode"
            :items="[{ label: t('page.companyMembers.addModal.tabExisting'), value: 'existing', icon: 'i-lucide-search' }, { label: t('page.companyMembers.addModal.tabNew'), value: 'new', icon: 'i-lucide-user-plus' }]"
            :content="false"
            class="w-full"
          />
          <UFormField v-if="addMode === 'existing'" :label="t('page.companyMembers.addModal.user')" required>
            <UserPicker v-model="candidate" :company-id="ctx.companyId.value" />
          </UFormField>
          <UForm v-else :state="newUser" :validate="validateNewUser" :validate-on="['blur']" class="space-y-4">
            <UFormField :label="t('common.name')" name="name" required>
              <UInput v-model="newUser.name" :placeholder="t('page.companyMembers.addModal.namePlaceholder')" class="w-full" />
            </UFormField>
            <IdentifierFields :state="newUser" />
            <UFormField :label="t('page.companyMembers.addModal.passwordLabel')" name="password" :help="t('page.companyMembers.addModal.passwordHelp')">
              <UInput v-model="newUser.password" type="password" autocomplete="new-password" :placeholder="t('page.companyMembers.addModal.passwordPlaceholder', { n: policy.policy.value.min_length })" class="w-full" />
            </UFormField>
          </UForm>
          <UAlert
            v-if="addMode === 'existing' && !auth.isPlatformAdmin"
            color="info"
            variant="subtle"
            icon="i-lucide-mail-open"
            :description="t('page.companyMembers.addModal.inviteInfo')"
          />
          <UFormField v-else :label="t('common.status')" :help="t('page.companyMembers.addModal.statusHelp')">
            <URadioGroup
              v-model="addStatus"
              orientation="horizontal"
              :items="[{ label: t('status.active'), value: 'active' }, { label: t('status.invited'), value: 'invited' }]"
            />
          </UFormField>
          <UCheckbox
            v-if="canGrantAdmin"
            v-model="makeAdmin"
            :label="t('page.companyMembers.addModal.makeAdmin')"
            :description="t('page.companyMembers.addModal.makeAdminDescription')"
          />
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="ghost" @click="showAdd = false">{{ t('common.cancel') }}</UButton>
          <UButton :disabled="!canSubmitAdd" :loading="adding" @click="addMember">{{ t('page.companyMembers.addModal.submit') }}</UButton>
        </div>
      </template>
    </UModal>
    <ActivationModal v-if="activation" :open="true" :activation="activation" @close="activation = null" />
  </CompanyPage>
</template>
