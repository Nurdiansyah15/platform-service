<script setup lang="ts">
import type {
  ActivationResponse,
  BranchResponse,
  CompanyMemberResponse,
  EffectivePermission,
  MemberActivationResponse,
  MemberStatus,
  RoleAssignmentDetail,
  RolePermissionResponse,
  RoleResponse,
} from '~/types/api'

const ctx = useCompanyContext()
const perms = useCompanyPermissions()
const auth = useAuthStore()
const route = useRoute()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()
const { t } = useI18n()

const userId = computed(() => String(route.params.userId))
const base = computed(() => `/companies/${ctx.companyId.value}`)

const member = ref<CompanyMemberResponse | null>(null)
const memberError = ref('')
const solutionId = ref<string | undefined>()

const assignments = ref<RoleAssignmentDetail[]>([])
const permissions = ref<EffectivePermission[]>([])
const roles = ref<RoleResponse[]>([])
const branches = ref<BranchResponse[]>([])
const loadingAccess = ref(false)
const scopeTypes = useScopeTypes(solutionId)
const showCode = useShowPermissionCode()

async function loadMember() {
  memberError.value = ''
  try {
    member.value = (await api.get<CompanyMemberResponse>(`/api/v1/companies/${ctx.companyId.value}/members/${userId.value}`)).data
  } catch (err) {
    memberError.value = (err as { message?: string }).message || t('page.companyMember.loadFailed')
  }
}

async function loadBranches() {
  try {
    branches.value = (await api.get<BranchResponse[]>(`/api/v1/companies/${ctx.companyId.value}/branches`, { query: { limit: 100 } })).data
  } catch {
    branches.value = []
  }
}

async function loadAccess() {
  if (!solutionId.value) return
  loadingAccess.value = true
  try {
    const userBase = `/api/v1/companies/${ctx.companyId.value}/users/${userId.value}`
    const query = { solution_id: solutionId.value }
    const [a, p, r] = await Promise.all([
      api.get<RoleAssignmentDetail[]>(`${userBase}/role-assignments`, { query }),
      api.get<EffectivePermission[]>(`${userBase}/effective-permissions`, { query }),
      api.get<RoleResponse[]>(`/api/v1/companies/${ctx.companyId.value}/solutions/${solutionId.value}/roles`, { query: { limit: 200 } }),
    ])
    assignments.value = a.data
    permissions.value = p.data
    roles.value = r.data
  } catch (err) {
    toastError(err, t('page.companyMember.toast.loadRolesFailed'))
  } finally {
    loadingAccess.value = false
  }
}

watch(solutionId, loadAccess)
watch(ctx.canAccess, (ok) => {
  if (ok) {
    loadMember()
    loadBranches()
  }
}, { immediate: true })

// ── Status anggota ──
async function setStatus(next: MemberStatus) {
  if (!member.value) return
  if (next === 'inactive') {
    const ok = await confirm({
      title: t('page.companyMember.confirm.removeTitle', { name: member.value.name }),
      description: t('page.companyMember.confirm.removeDescription'),
      confirmLabel: t('page.companyMember.confirm.removeLabel'),
      danger: true,
    })
    if (!ok) return
  }
  try {
    member.value = (await api.patch<CompanyMemberResponse>(
      `/api/v1/companies/${ctx.companyId.value}/members/${userId.value}`, { status: next },
    )).data
    toast.add({ title: t('page.companyMember.toast.statusUpdated'), color: 'success' })
    loadAccess()
  } catch (err) {
    toastError(err)
  }
}

// ── Aktivasi & undangan ──
const activation = ref<(ActivationResponse & { name: string }) | null>(null)
const resending = ref(false)

async function resend(delivery?: 'link' | 'email') {
  if (!member.value) return
  resending.value = true
  try {
    const res = (await api.post<MemberActivationResponse>(
      `/api/v1/companies/${ctx.companyId.value}/members/${userId.value}/invitation/resend`, delivery ? { delivery } : {},
    )).data
    if (res.activation) activation.value = { name: res.name, ...res.activation }
    else toast.add({ title: t('page.companyMember.toast.invitationRenewed'), color: 'success' })
    await loadMember()
  } catch (err) {
    toastError(err)
  } finally {
    resending.value = false
  }
}

const isSelf = computed(() => member.value?.user_id === auth.user?.id)
/** Company hanya berkuasa atas akun yang keanggotaannya sudah disetujui (atau dibuatnya). */
const joined = computed(() => member.value?.status === 'active' || member.value?.status === 'suspended')
const canActivate = computed(() => member.value?.status === 'suspended'
  || (auth.isPlatformAdmin && !!member.value && member.value.status !== 'active'))

// ── Reset password ──
const showReset = ref(false)
const resetting = ref(false)
const resetError = ref('')
const resetResult = ref<{ delivery: string; link: string | null; expires_at: string } | null>(null)

function openReset() {
  resetResult.value = null
  resetError.value = ''
  showReset.value = true
}

async function issueReset(delivery: 'link' | 'email') {
  resetting.value = true
  resetError.value = ''
  try {
    resetResult.value = (await api.post<NonNullable<typeof resetResult.value>>(
      `/api/v1/companies/${ctx.companyId.value}/users/${userId.value}/password-reset`, { delivery },
    )).data
  } catch (err) {
    resetError.value = (err as { message?: string }).message || t('page.companyMember.reset.failed')
  } finally {
    resetting.value = false
  }
}

// ── Identifier login ──
const showIdentifiers = ref(false)
const savingIdentifiers = ref(false)
const ids = reactive({ email: '', phone: '', username: '' })

function openIdentifiers() {
  Object.assign(ids, { email: member.value?.email ?? '', phone: member.value?.phone ?? '', username: member.value?.username ?? '' })
  showIdentifiers.value = true
}

async function saveIdentifiers() {
  if (!member.value) return
  const body = changedIdentifiers(ids, member.value)
  if (!Object.keys(body).length) {
    showIdentifiers.value = false
    return
  }
  savingIdentifiers.value = true
  try {
    await api.patch(`/api/v1/companies/${ctx.companyId.value}/users/${userId.value}/identifiers`, body)
    toast.add({ title: t('page.companyMember.toast.identifiersUpdated'), color: 'success' })
    showIdentifiers.value = false
    await loadMember()
  } catch (err) {
    toastError(err, t('page.companyMember.toast.identifiersFailed'))
  } finally {
    savingIdentifiers.value = false
  }
}

// ── Assign role ──
// Scope ditentukan role (scope_type tiap permission); saat memberi role, isi nilai untuk setiap
// scope_type non-company yang dipakai role (cabang mana, departemen mana, ...).
const showAssign = ref(false)
const assigning = ref(false)
const form = reactive<{ role_id?: string; values: Record<string, string>; labels: Record<string, string> }>({ values: {}, labels: {} })
const roleScopes = ref<string[] | null>(null) // scope_type unik permission role terpilih
const loadingRoleScopes = ref(false)

const roleItems = computed(() => roles.value.map(r => ({
  label: r.name,
  value: r.id,
  description: t('page.companyMember.assign.roleItemDescription', { code: r.code, kind: t(r.scope === 'company' ? 'page.companyMember.roleKind.custom' : 'page.companyMember.roleKind.global'), n: r.permission_count }, r.permission_count),
})))
// Batas pemberian role sesuai permission platform role.assign pemanggil (sama dengan server):
// role yang memberi permission ber-scope company / scope custom butuh role.assign level company;
// role yang seluruh permission-nya ber-scope cabang cukup role.assign di cabang itu. Role
// solution console (permission platform) hanya untuk Admin company.
const isConsole = computed(() => perms.isConsoleSolution(solutionId.value))
const canAssignHere = computed(() => perms.canAny('role.assign') && (!isConsole.value || perms.isCompanyAdmin.value))
const canAssignCompany = computed(() => perms.can('role.assign'))
const assignableBranches = computed(() => branches.value.filter(b => perms.canInBranch('role.assign', b.id)))
const branchItems = computed(() => assignableBranches.value.map(b => ({ label: b.name, value: b.id, description: b.code })))

/** Scope yang butuh nilai untuk role terpilih (selain company), urut: cabang lalu scope custom. */
const requiredScopes = computed(() => (roleScopes.value ?? [])
  .filter(t => t !== 'company')
  .sort((a, b) => (a === 'branch' ? -1 : b === 'branch' ? 1 : a.localeCompare(b)))
  .map(t => ({ type: t, name: scopeTypes.nameOf(t), meta: scopeTypes.items.value.find(s => s.code === t) })))
const needsCompanyLevel = computed(() => !roleScopes.value?.length || roleScopes.value.some(t => t !== 'branch'))
const assignAllowed = computed(() => !needsCompanyLevel.value || canAssignCompany.value)
const canSubmitAssign = computed(() => !!form.role_id && roleScopes.value !== null && assignAllowed.value
  && requiredScopes.value.every(s => !!form.values[s.type]?.trim()))

watch(() => form.role_id, async (roleId) => {
  form.values = {}
  form.labels = {}
  roleScopes.value = null
  if (!roleId) return
  loadingRoleScopes.value = true
  try {
    const res = await api.get<RolePermissionResponse[]>(`/api/v1/roles/${roleId}/permissions`)
    roleScopes.value = [...new Set(res.data.map(p => p.scope_type))]
    if (roleScopes.value.includes('branch') && !canAssignCompany.value && assignableBranches.value.length === 1) {
      form.values.branch = assignableBranches.value[0]!.id
    }
  } catch (err) {
    toastError(err, t('page.companyMember.toast.loadRolePermissionsFailed'))
  } finally {
    loadingRoleScopes.value = false
  }
})

// Sama dengan aturan server (assignScope): role.assign level cabang cukup hanya bila seluruh
// permission role ber-scope branch dan nilai assignment hanya branch; selain itu level company.
function canRevoke(a: RoleAssignmentDetail) {
  if (perms.isConsoleSolution(a.solution_id) && !perms.isCompanyAdmin.value) return false
  const branch = a.scope_values.branch
  const branchOnly = a.role_scope_types.every(t => t === 'branch')
    && Object.keys(a.scope_values).every(k => k === 'branch')
  if (branchOnly && branch) return perms.canInBranch('role.assign', branch)
  return perms.can('role.assign')
}

watch(showAssign, (v) => {
  if (v) Object.assign(form, { role_id: undefined, values: {}, labels: {} })
})

// Role diri sendiri berubah → muat ulang permission platform agar tampilan ikut menyesuaikan.
function afterAccessChange() {
  loadAccess()
  if (userId.value === auth.user?.id) perms.load(true)
}

async function assign() {
  assigning.value = true
  try {
    const values: Record<string, string> = {}
    const labels: Record<string, string> = {}
    for (const s of requiredScopes.value) {
      values[s.type] = form.values[s.type]!.trim()
      const label = form.labels[s.type]?.trim()
      if (label && s.type !== 'branch') labels[s.type] = label
    }
    await api.post(`/api/v1/companies/${ctx.companyId.value}/users/${userId.value}/role-assignments`, {
      role_id: form.role_id, scope_values: values, scope_labels: labels,
    })
    toast.add({ title: t('page.companyMember.toast.roleAdded'), color: 'success' })
    showAssign.value = false
    afterAccessChange()
  } catch (err) {
    toastError(err, t('page.companyMember.toast.roleAddFailed'))
  } finally {
    assigning.value = false
  }
}

async function revoke(a: RoleAssignmentDetail) {
  const ok = await confirm({
    title: t('page.companyMember.confirm.revokeTitle', { role: a.role_name }),
    description: t('page.companyMember.confirm.revokeDescription', { scope: assignmentScopeText(a) }),
    confirmLabel: t('page.companyMember.confirm.revokeLabel'),
    danger: true,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/role-assignments/${a.id}`)
    toast.add({ title: t('page.companyMember.toast.roleRevoked'), color: 'success' })
    afterAccessChange()
  } catch (err) {
    toastError(err)
  }
}

// ── Permission efektif dikelompokkan per grup katalog (fallback prefix code) ──
const permissionGroups = computed(() => flattenPermissionGroups(
  groupPermissions(permissions.value.map(p => ({ ...p, code: p.permission, name: p.name || p.permission })))))

function assignmentScopeText(a: RoleAssignmentDetail) {
  if (!a.scopes.length) return t('page.companyMember.scope.wholeCompany')
  return a.scopes.map(s => t('page.companyMember.scope.named', { type: scopeTypes.nameOf(s.type), name: s.name })).join(', ')
}

function scopeIcon(type: string) {
  return type === 'company' ? 'i-lucide-building-2' : type === 'branch' ? 'i-lucide-git-branch' : 'i-lucide-layers'
}

function scopeLabel(type: string, id: string) {
  if (type === 'company') return t('page.companyMember.scope.wholeCompany')
  if (type === 'branch') return branches.value.find(b => b.id === id)?.name ?? t('page.companyMember.scope.branchFallback')
  const named = assignments.value.flatMap(a => a.scopes).find(s => s.type === type && s.value === id)?.name ?? id
  return t('page.companyMember.scope.named', { type: scopeTypes.nameOf(type), name: named })
}
</script>

<template>
  <CompanyPage
    :title="member?.name ?? t('page.companyMember.fallbackTitle')"
    :section="{ label: t('nav.members'), to: `${base}/members` }"
    :trail="member ? [{ label: member.name }] : []"
  >
    <template #title-trailing>
      <StatusBadge v-if="member" :status="member.status" />
    </template>
    <template #description>
      <USkeleton v-if="!member && !memberError" class="h-4 w-48" />
      <p v-else-if="member" class="text-sm text-muted">
        {{ identifierOf(member) }} <span class="text-dimmed">{{ t('page.companyMember.joined', { date: formatDate(member.joined_at) }) }}</span>
      </p>
    </template>
    <template #actions>
      <template v-if="member && perms.can('member.manage')">
        <template v-if="member.status !== 'inactive' && !member.has_password">
          <UButton icon="i-lucide-link" variant="soft" :loading="resending" @click="resend('link')">{{ t('page.companyMember.actions.activationLink') }}</UButton>
          <UButton v-if="member.email" icon="i-lucide-mail" color="neutral" variant="soft" :loading="resending" @click="resend('email')">
            {{ t('page.companyMember.actions.sendActivation') }}
          </UButton>
        </template>
        <UButton v-else-if="member.status === 'invited'" icon="i-lucide-send" variant="soft" :loading="resending" @click="resend()">
          {{ t('page.companyMember.actions.resendInvitation') }}
        </UButton>
        <UButton v-if="canActivate" icon="i-lucide-check" variant="soft" @click="setStatus('active')">{{ t('page.companyMember.actions.activate') }}</UButton>
        <UButton
          v-if="joined && member.has_password && !isSelf"
          icon="i-lucide-key-round"
          color="neutral"
          variant="soft"
          @click="openReset"
        >
          {{ t('page.companyMember.actions.resetPassword') }}
        </UButton>
        <UButton
          v-if="joined && !isSelf"
          icon="i-lucide-id-card"
          color="neutral"
          variant="soft"
          @click="openIdentifiers"
        >
          {{ t('page.companyMember.actions.changeLogin') }}
        </UButton>
        <UButton v-if="member.status === 'active' && !isSelf" icon="i-lucide-pause" color="neutral" variant="soft" @click="setStatus('suspended')">
          {{ t('page.companyMember.actions.suspend') }}
        </UButton>
        <UButton v-if="member.status !== 'inactive' && !isSelf" icon="i-lucide-user-minus" color="error" variant="ghost" @click="setStatus('inactive')">
          {{ member.status === 'invited' ? t('page.companyMember.actions.cancelInvitation') : t('page.companyMember.actions.remove') }}
        </UButton>
      </template>
    </template>
    <UAlert v-if="memberError" color="error" variant="subtle" :title="memberError" />

    <UModal v-model:open="showIdentifiers" :title="t('page.companyMember.identifiers.title')" :description="member?.name">
      <template #body>
        <UForm :state="ids" :validate="validateIdentifiers" class="space-y-4" @submit="saveIdentifiers">
          <IdentifierFields :state="ids" />
          <p class="text-sm text-muted">{{ t('page.companyMember.identifiers.note') }}</p>
          <div class="flex justify-end gap-2">
            <UButton color="neutral" variant="ghost" @click="showIdentifiers = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="savingIdentifiers">{{ t('common.save') }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>

    <UModal v-model:open="showReset" :title="t('page.companyMember.reset.title')" :description="member?.name" @after:leave="resetResult = null">
      <template #body>
        <div class="space-y-4">
          <UAlert v-if="resetError" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="resetError" />
          <template v-if="resetResult?.link">
            <UAlert
              color="warning"
              variant="subtle"
              icon="i-lucide-key-round"
              :title="t('page.companyMember.reset.linkTitle')"
              :description="t('page.companyMember.reset.linkDescription', { date: formatDate(resetResult.expires_at) })"
            />
            <div class="flex items-center rounded-md border border-default px-3 py-2">
              <CopyText :value="resetResult.link" mono />
            </div>
          </template>
          <UAlert v-else-if="resetResult" color="success" variant="subtle" icon="i-lucide-mail-check" :title="t('page.companyMember.reset.sentTitle')" />
          <template v-else>
            <p class="text-sm text-muted">{{ t('page.companyMember.reset.intro') }}</p>
            <div class="flex flex-wrap justify-end gap-2">
              <UButton color="neutral" variant="outline" icon="i-lucide-mail" :loading="resetting" @click="issueReset('email')">{{ t('page.companyMember.reset.sendEmail') }}</UButton>
              <UButton icon="i-lucide-link" :loading="resetting" @click="issueReset('link')">{{ t('page.companyMember.reset.createLink') }}</UButton>
            </div>
          </template>
        </div>
      </template>
    </UModal>

    <template v-if="!memberError">
      <!-- Pilih solution -->
      <div class="flex flex-wrap items-center gap-3 rounded-lg border border-default bg-elevated/30 p-3">
        <span class="text-sm text-muted">{{ t('page.companyMember.solutionPicker') }}</span>
        <SolutionSelect v-model="solutionId" />
      </div>

      <div class="grid gap-6 lg:grid-cols-2">
        <!-- Role -->
        <SectionCard :title="t('page.companyMember.roles.title')" :description="t('page.companyMember.roles.description')">
          <template #actions>
            <UButton
              v-if="canAssignHere"
              icon="i-lucide-plus"
              size="sm"
              :disabled="!solutionId || !member || member.status === 'inactive'"
              @click="showAssign = true"
            >
              {{ t('page.companyMember.roles.add') }}
            </UButton>
          </template>

          <div v-if="loadingAccess && !assignments.length" class="space-y-2">
            <USkeleton v-for="i in 2" :key="i" class="h-14 w-full" />
          </div>
          <UEmpty
            v-else-if="!assignments.length"
            icon="i-lucide-shield-off"
            :title="t('page.companyMember.roles.emptyTitle')"
            :description="member?.status === 'inactive' ? t('page.companyMember.roles.emptyRemoved') : member?.status === 'active' ? t('page.companyMember.roles.emptyActive') : t('page.companyMember.roles.emptyPending')"
            variant="naked"
          />
          <ul v-else class="divide-y divide-default rounded-lg border border-default">
            <li v-for="a in assignments" :key="a.id" class="flex items-center justify-between gap-3 px-4 py-3">
              <div class="min-w-0">
                <NuxtLink :to="`${base}/roles/${a.role_id}`" class="font-medium text-highlighted hover:text-primary">
                  {{ a.role_name }}
                </NuxtLink>
                <p class="flex flex-wrap items-center gap-1.5 text-xs text-muted">
                  <UBadge size="xs" variant="subtle" :color="a.role_is_global ? 'neutral' : 'primary'">
                    {{ a.role_is_global ? t('page.companyMember.roleKind.global') : t('page.companyMember.roleKind.custom') }}
                  </UBadge>
                  <template v-if="!a.scopes.length">
                    <UIcon name="i-lucide-building-2" class="size-3.5" /> {{ t('page.companyMember.scope.wholeCompanyLabel') }}
                  </template>
                  <span v-for="sc in a.scopes" :key="sc.type" class="inline-flex items-center gap-1">
                    <UIcon :name="scopeIcon(sc.type)" class="size-3.5" />
                    {{ scopeTypes.nameOf(sc.type) }}: {{ sc.name }}
                  </span>
                </p>
              </div>
              <UTooltip v-if="canRevoke(a)" :text="t('page.companyMember.roles.revoke')">
                <UButton icon="i-lucide-x" color="neutral" variant="ghost" size="sm" :aria-label="t('page.companyMember.roles.revoke')" @click="revoke(a)" />
              </UTooltip>
            </li>
          </ul>
        </SectionCard>

        <!-- Permission efektif -->
        <SectionCard :title="t('page.companyMember.access.title')" :description="t('page.companyMember.access.description')">
          <div v-if="loadingAccess && !permissions.length" class="space-y-2">
            <USkeleton v-for="i in 3" :key="i" class="h-8 w-full" />
          </div>
          <UEmpty v-else-if="!permissions.length" icon="i-lucide-key-round" :title="t('page.companyMember.access.emptyTitle')" :description="t('page.companyMember.access.emptyDescription')" variant="naked" />
          <div v-else class="space-y-4">
            <div class="flex justify-end">
              <USwitch v-model="showCode" :label="t('page.companyMember.access.showCode')" size="sm" />
            </div>
            <div v-for="g in permissionGroups" :key="g.key">
              <p class="mb-1.5 text-xs font-semibold uppercase tracking-wide text-dimmed">{{ g.label }}</p>
              <ul class="space-y-1.5">
                <li v-for="p in g.items" :key="p.permission" class="flex flex-wrap items-center justify-between gap-2 text-sm">
                  <span class="min-w-0">
                    <span class="block text-highlighted">{{ p.name }}</span>
                    <span v-if="showCode" class="block font-mono text-xs text-dimmed">{{ p.permission }}</span>
                  </span>
                  <span class="flex flex-wrap gap-1">
                    <UBadge v-for="(gr, i) in p.grants" :key="i" size="xs" color="neutral" variant="outline">
                      {{ gr.role_code }} · {{ scopeLabel(gr.scope_type, gr.scope_id) }}
                    </UBadge>
                  </span>
                </li>
              </ul>
            </div>
          </div>
        </SectionCard>
      </div>
    </template>

    <ActivationModal v-if="activation" :open="true" :activation="activation" @close="activation = null" />

    <UModal v-model:open="showAssign" :title="t('page.companyMember.assign.title')" :description="member ? t('page.companyMember.assign.description', { name: member.name }) : undefined">
      <template #body>
        <div class="space-y-4">
          <UFormField :label="t('page.companyMember.assign.roleLabel')" required>
            <USelectMenu
              v-model="form.role_id"
              :items="roleItems"
              value-key="value"
              :placeholder="t('page.companyMember.assign.rolePlaceholder')"
              :search-input="{ placeholder: t('page.companyMember.assign.roleSearch') }"
              class="w-full"
            />
          </UFormField>
          <USkeleton v-if="loadingRoleScopes" class="h-10 w-full" />
          <template v-else-if="form.role_id && roleScopes">
            <UAlert
              v-if="!assignAllowed"
              color="warning"
              variant="subtle"
              icon="i-lucide-lock"
              :title="t('page.companyMember.assign.companyLevelTitle')"
              :description="t('page.companyMember.assign.companyLevelDescription')"
            />
            <p v-else-if="!requiredScopes.length" class="text-sm text-muted">
              {{ t('page.companyMember.assign.noScope') }}
            </p>
            <template v-for="sc in requiredScopes" :key="sc.type">
              <UFormField v-if="sc.type === 'branch'" :label="t('page.companyMember.assign.branchLabel')" required :help="t('page.companyMember.assign.branchHelp')">
                <USelectMenu
                  v-model="form.values.branch"
                  :items="canAssignCompany ? branches.map(b => ({ label: b.name, value: b.id, description: b.code })) : branchItems"
                  value-key="value"
                  :placeholder="t('page.companyMember.assign.branchPlaceholder')"
                  class="w-full"
                />
              </UFormField>
              <div v-else class="grid gap-3 sm:grid-cols-2">
                <UFormField :label="t('page.companyMember.assign.scopeIdLabel', { name: sc.name })" required :help="sc.meta?.description ?? t('page.companyMember.assign.scopeIdHelp')">
                  <UInput v-model="form.values[sc.type]" :placeholder="t('page.companyMember.assign.scopeIdPlaceholder', { name: sc.name.toLowerCase() })" class="w-full" />
                </UFormField>
                <UFormField :label="t('page.companyMember.assign.displayNameLabel')" :help="t('page.companyMember.assign.displayNameHelp')">
                  <UInput v-model="form.labels[sc.type]" :placeholder="t('page.companyMember.assign.displayNamePlaceholder', { name: sc.name.toLowerCase() })" class="w-full" />
                </UFormField>
              </div>
            </template>
          </template>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="ghost" @click="showAssign = false">{{ t('common.cancel') }}</UButton>
          <UButton
            :loading="assigning"
            :disabled="!canSubmitAssign"
            @click="assign"
          >
            {{ t('page.companyMember.assign.submit') }}
          </UButton>
        </div>
      </template>
    </UModal>
  </CompanyPage>
</template>
