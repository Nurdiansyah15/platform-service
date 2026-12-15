<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { CompanyResponse, UpdateUserRequest, UserDetailResponse, UserResponse, UserStatus } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const { t } = useI18n()
const route = useRoute()
const auth = useAuthStore()
const api = useApi()
const toast = useToast()
const { toastError, fieldErrors } = useApiError()
const { confirm } = useConfirm()
const profileForm = useTemplateRef('profileForm')

const userId = computed(() => String(route.params.userId))
const isSelf = computed(() => auth.user?.id === userId.value)
const user = ref<UserDetailResponse | null>(null)
const error = ref('')

const profile = reactive({ name: '', email: '', phone: '', username: '', admin: false })
const savingProfile = ref(false)
const newPassword = ref('')
const showPassword = ref(false)
const resetting = ref(false)

function fill(u: UserResponse) {
  Object.assign(profile, { name: u.name, email: u.email ?? '', phone: u.phone ?? '', username: u.username ?? '', admin: u.is_platform_admin })
}

async function load() {
  error.value = ''
  try {
    user.value = (await api.get<UserDetailResponse>(`/api/v1/users/${userId.value}`)).data
    fill(user.value)
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.adminUser.loadFailed')
  }
}
watch(userId, load, { immediate: true })

function apply(u: UserResponse) {
  if (user.value) user.value = { ...user.value, ...u }
  fill(u)
}

const dirty = computed(() => !!user.value && (
  profile.name.trim() !== user.value.name
  || Object.keys(changedIdentifiers(profile, user.value)).length > 0
  || profile.admin !== user.value.is_platform_admin))

function validateProfile(s: typeof profile): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('common.nameRequired') })
  errors.push(...validateIdentifiers(s))
  return errors
}

async function saveProfile(e: FormSubmitEvent<typeof profile>) {
  if (!user.value) return
  const body: UpdateUserRequest = {}
  if (e.data.name.trim() !== user.value.name) body.name = e.data.name.trim()
  Object.assign(body, changedIdentifiers(e.data, user.value))
  if (e.data.admin !== user.value.is_platform_admin) {
    const ok = await confirm({
      title: e.data.admin ? t('page.adminUser.confirmAdmin.grantTitle') : t('page.adminUser.confirmAdmin.revokeTitle'),
      description: e.data.admin
        ? t('page.adminUser.confirmAdmin.grantDescription', { name: user.value.name })
        : t('page.adminUser.confirmAdmin.revokeDescription', { name: user.value.name }),
      confirmLabel: e.data.admin ? t('page.adminUser.confirmAdmin.grantConfirm') : t('page.adminUser.confirmAdmin.revokeConfirm'),
      danger: e.data.admin,
    })
    if (!ok) return
    body.is_platform_admin = e.data.admin
  }
  savingProfile.value = true
  try {
    apply((await api.patch<UserResponse>(`/api/v1/users/${userId.value}`, body)).data)
    toast.add({ title: t('page.adminUser.toast.updated'), color: 'success' })
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) profileForm.value?.setErrors(fields)
    else toastError(err, t('page.adminUser.toast.updateFailed'))
  } finally {
    savingProfile.value = false
  }
}

function generate() {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789'
  const buf = new Uint32Array(14)
  crypto.getRandomValues(buf)
  newPassword.value = Array.from(buf, n => chars[n % chars.length]).join('') + '-a' + (buf[0]! % 8 + 2)
  showPassword.value = true
}

async function resetPassword() {
  const ok = await confirm({
    title: t('page.adminUser.password.confirmTitle'),
    description: t('page.adminUser.password.confirmDescription'),
    confirmLabel: t('page.adminUser.password.submit'),
  })
  if (!ok) return
  resetting.value = true
  try {
    apply((await api.patch<UserResponse>(`/api/v1/users/${userId.value}`, { password: newPassword.value })).data)
    newPassword.value = ''
    showPassword.value = false
    toast.add({ title: t('page.adminUser.toast.passwordSet'), color: 'success' })
  } catch (err) {
    toastError(err, t('page.adminUser.toast.passwordFailed'))
  } finally {
    resetting.value = false
  }
}

const statusActions = computed<{ status: UserStatus; label: string; description: string; color: 'success' | 'warning' | 'error' }[]>(() => [
  { status: 'active', label: t('page.adminUser.status.activate'), description: t('page.adminUser.status.activateDescription'), color: 'success' },
  { status: 'inactive', label: t('page.adminUser.status.deactivate'), description: t('page.adminUser.status.deactivateDescription'), color: 'warning' },
  { status: 'suspended', label: t('page.adminUser.status.suspend'), description: t('page.adminUser.status.suspendDescription'), color: 'error' },
])

async function changeStatus(next: UserStatus) {
  if (!user.value) return
  const meta = statusActions.value.find(a => a.status === next)!
  if (next !== 'active') {
    const ok = await confirm({ title: t('page.adminUser.status.confirmTitle', { action: meta.label, name: user.value.name }), description: meta.description, confirmLabel: meta.label, danger: true })
    if (!ok) return
  }
  try {
    apply((await api.patch<UserResponse>(`/api/v1/users/${userId.value}/status`, { status: next })).data)
    toast.add({ title: t('page.adminUser.toast.statusChanged', { status: statusMeta(next).label }), color: 'success' })
  } catch (err) {
    toastError(err)
  }
}

// ── Tambahkan ke company ──
const showAddCompany = ref(false)
const companies = ref<CompanyResponse[]>([])
const companyId = ref<string | undefined>()
const addStatus = ref<'active' | 'invited'>('active')
const addingCompany = ref(false)
const companyItems = computed(() => companies.value
  .filter(c => !user.value?.memberships.some(m => m.company_id === c.id && m.member_status !== 'inactive'))
  .map(c => ({ label: c.name, value: c.id, description: c.slug })))

watch(showAddCompany, async (v) => {
  if (!v) return
  companyId.value = undefined
  addStatus.value = 'active'
  try {
    companies.value = (await api.get<CompanyResponse[]>('/api/v1/companies', { query: { limit: 100, status: 'active' } })).data
  } catch (err) {
    toastError(err, t('page.adminUser.toast.companiesFailed'))
  }
})

async function addToCompany() {
  if (!companyId.value) return
  addingCompany.value = true
  try {
    await api.post(`/api/v1/companies/${companyId.value}/members`, { user_id: userId.value, status: addStatus.value })
    toast.add({ title: t('page.adminUser.toast.added'), color: 'success' })
    showAddCompany.value = false
    load()
  } catch (err) {
    toastError(err, t('page.adminUser.toast.addFailed'))
  } finally {
    addingCompany.value = false
  }
}

const policy = usePasswordPolicy()
</script>

<template>
  <AppPage
    :title="user?.name ?? t('page.adminUser.fallbackTitle')"
    :breadcrumbs="[{ label: t('nav.users'), icon: 'i-lucide-user-cog', to: '/admin/users' }, { label: user?.name ?? '…' }]"
  >
    <template #title-trailing>
      <template v-if="user">
        <StatusBadge :status="user.status" />
        <UBadge v-if="user.is_platform_admin" variant="subtle" color="primary" size="sm">{{ t('page.adminUser.platformAdmin') }}</UBadge>
        <UBadge v-if="isSelf" variant="outline" color="neutral" size="sm">{{ t('page.adminUser.you') }}</UBadge>
      </template>
    </template>
    <template #description>
      <p v-if="user" class="text-sm text-muted">{{ t('page.adminUser.subtitle', { identifier: identifierOf(user), date: formatDate(user.created_at) }) }}</p>
    </template>
    <UAlert v-if="error" color="error" variant="subtle" :title="error"
      :actions="[{ label: t('page.adminUser.backToList'), color: 'neutral', variant: 'outline', to: '/admin/users' }]" />

    <template v-else-if="user">
      <div class="grid gap-6 lg:grid-cols-2">
        <SectionCard :title="t('page.adminUser.profile.title')">
          <UForm ref="profileForm" :state="profile" :validate="validateProfile" class="space-y-4" @submit="saveProfile">
            <UFormField :label="t('page.adminUser.profile.name')" name="name" required>
              <UInput v-model="profile.name" class="w-full" />
            </UFormField>
            <IdentifierFields :state="profile" />
            <USwitch
              v-model="profile.admin"
              :label="t('page.adminUser.platformAdmin')"
              :disabled="isSelf && user.is_platform_admin"
              :description="isSelf && user.is_platform_admin ? t('page.adminUser.profile.adminSelfHelp') : t('page.adminUser.profile.adminHelp')"
            />
            <UButton type="submit" :loading="savingProfile" :disabled="!dirty">{{ t('common.saveChanges') }}</UButton>
          </UForm>
        </SectionCard>

        <div class="space-y-6">
          <SectionCard :title="t('page.adminUser.password.title')" :description="user.has_password ? t('page.adminUser.password.descriptionSet') : t('page.adminUser.password.descriptionUnset')">
            <form class="space-y-3" @submit.prevent="resetPassword">
              <UFieldGroup class="w-full">
                <UInput v-model="newPassword" :type="showPassword ? 'text' : 'password'" :placeholder="t('page.adminUser.password.placeholder', { min: policy.policy.value.min_length })" class="flex-1" autocomplete="new-password" />
                <UButton color="neutral" variant="outline" :icon="showPassword ? 'i-lucide-eye-off' : 'i-lucide-eye'" :aria-label="t('page.adminUser.password.show')" @click="showPassword = !showPassword" />
                <UButton color="neutral" variant="outline" icon="i-lucide-wand-sparkles" @click="generate">{{ t('page.adminUser.password.generate') }}</UButton>
              </UFieldGroup>
              <div class="flex items-center gap-2">
                <UButton type="submit" :loading="resetting" :disabled="!!policy.check(newPassword)">{{ t('page.adminUser.password.submit') }}</UButton>
                <CopyText v-if="newPassword && showPassword" :value="newPassword" :label="t('common.copy')" />
              </div>
            </form>
          </SectionCard>

          <SectionCard :title="t('page.adminUser.status.title')">
            <ul class="divide-y divide-default rounded-lg border border-default">
              <li v-for="a in statusActions.filter(x => x.status !== user?.status)" :key="a.status" class="flex items-center justify-between gap-4 p-3">
                <div>
                  <p class="text-sm font-medium text-highlighted">{{ a.label }}</p>
                  <p class="text-xs text-muted">{{ a.description }}</p>
                </div>
                <UButton
                  size="sm"
                  :color="a.color"
                  variant="outline"
                  :disabled="isSelf && a.status !== 'active'"
                  @click="changeStatus(a.status)"
                >
                  {{ a.label }}
                </UButton>
              </li>
            </ul>
            <p v-if="isSelf" class="text-xs text-muted">{{ t('page.adminUser.status.selfNote') }}</p>
          </SectionCard>
        </div>
      </div>

      <SectionCard :title="t('page.adminUser.memberships.title')">
        <template #actions>
          <UButton icon="i-lucide-plus" size="sm" @click="showAddCompany = true">{{ t('page.adminUser.memberships.add') }}</UButton>
        </template>
        <UEmpty v-if="!user.memberships.length" icon="i-lucide-building-2" :title="t('page.adminUser.memberships.empty')" variant="naked" />
        <ul v-else class="divide-y divide-default rounded-lg border border-default">
          <li v-for="m in user.memberships" :key="m.company_id">
            <NuxtLink :to="`/companies/${m.company_id}/members/${user.id}`" class="flex items-center gap-3 px-4 py-3 hover:bg-elevated/40">
              <UAvatar :text="initials(m.company_name)" size="sm" class="rounded-md" />
              <span class="min-w-0 flex-1">
                <span class="block truncate font-medium text-highlighted">{{ m.company_name }}</span>
                <span class="block truncate text-xs text-muted">{{ t('page.adminUser.memberships.joined', { slug: m.company_slug, date: formatDate(m.joined_at) }) }}</span>
              </span>
              <StatusBadge :status="m.member_status" />
              <UIcon name="i-lucide-chevron-right" class="size-4 text-dimmed" />
            </NuxtLink>
          </li>
        </ul>
      </SectionCard>
    </template>

    <div v-else class="space-y-3">
      <USkeleton class="h-12 w-64" />
      <USkeleton class="h-56 w-full" />
    </div>

    <UModal v-model:open="showAddCompany" :title="t('page.adminUser.addCompany.title')" :description="user ? t('page.adminUser.addCompany.description', { name: user.name }) : undefined">
      <template #body>
        <div class="space-y-4">
          <UFormField :label="t('page.adminUser.addCompany.company')" required>
            <USelectMenu
              v-model="companyId"
              :items="companyItems"
              value-key="value"
              :placeholder="t('page.adminUser.addCompany.placeholder')"
              :search-input="{ placeholder: t('page.adminUser.addCompany.searchPlaceholder') }"
              class="w-full"
            />
          </UFormField>
          <UFormField :label="t('common.status')">
            <URadioGroup
              v-model="addStatus"
              orientation="horizontal"
              :items="[{ label: t('status.active'), value: 'active' }, { label: t('status.invited'), value: 'invited' }]"
            />
          </UFormField>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="ghost" @click="showAddCompany = false">{{ t('common.cancel') }}</UButton>
          <UButton :disabled="!companyId" :loading="addingCompany" @click="addToCompany">{{ t('page.adminUser.addCompany.submit') }}</UButton>
        </div>
      </template>
    </UModal>
  </AppPage>
</template>
