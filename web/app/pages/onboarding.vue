<script setup lang="ts">
import type { CompanyResponse, InvitationResponse } from '~/types/api'

definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.onboarding.title') })

const auth = useAuthStore()
const route = useRoute()
const api = useApi()
const { toastError } = useApiError()

const busyId = ref<string | null>(null)
const showCreate = ref(route.query.create === '1')

async function selectCompany(id: string) {
  busyId.value = id
  try {
    await auth.switchCompany(id)
    await navigateTo('/')
  } catch (err) {
    toastError(err, t('page.onboarding.selectFailed'))
  } finally {
    busyId.value = null
  }
}

async function onCreated(company: CompanyResponse) {
  await auth.loadCompanies()
  if (auth.isPlatformAdmin) {
    await navigateTo(`/companies/${company.id}`)
    return
  }
  await selectCompany(company.id)
}

async function logout() {
  await auth.logout()
  await navigateTo('/login')
}

const invitationCount = ref(0)

onMounted(() => {
  auth.loadCompanies()
  api.get<InvitationResponse[]>('/api/v1/auth/invitations')
    .then((res) => { invitationCount.value = res.data.length })
    .catch(() => {})
})
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">{{ t('page.onboarding.greeting', { name: auth.user?.name ?? '' }) }}</h1>
        <p class="text-sm text-muted">{{ t('page.onboarding.description') }}</p>
      </div>

      <UAlert
        v-if="invitationCount"
        color="info"
        variant="subtle"
        icon="i-lucide-mail-open"
        :title="t('page.onboarding.pendingInvitations', { n: invitationCount }, invitationCount)"
        :actions="[{ label: t('page.onboarding.viewInvitations'), to: '/invitations', variant: 'outline' }]"
      />

      <div v-if="auth.companies.length" class="space-y-2">
        <button
          v-for="c in auth.companies"
          :key="c.id"
          type="button"
          class="flex w-full items-center gap-3 rounded-lg border border-default p-3 text-left transition hover:border-primary hover:bg-primary/5 disabled:opacity-60"
          :disabled="!!busyId"
          @click="selectCompany(c.id)"
        >
          <UAvatar :text="initials(c.name)" class="rounded-md" />
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium text-highlighted">{{ c.name }}</span>
            <span class="block truncate text-xs text-muted">{{ c.slug }}</span>
          </span>
          <UBadge v-if="c.is_last" :label="t('page.auth.lastUsed')" color="neutral" variant="soft" size="sm" />
          <UIcon v-if="busyId === c.id" name="i-lucide-loader-circle" class="size-5 animate-spin text-muted" />
          <UIcon v-else name="i-lucide-chevron-right" class="size-5 text-dimmed" />
        </button>
      </div>
      <UEmpty
        v-else
        icon="i-lucide-building-2"
        :title="t('page.onboarding.emptyTitle')"
        :description="t('page.onboarding.emptyDescription')"
        variant="naked"
      />

      <div class="space-y-2">
        <UButton block icon="i-lucide-plus" :variant="auth.companies.length ? 'outline' : 'solid'" @click="showCreate = true">
          {{ t('page.onboarding.createCompany') }}
        </UButton>
        <UButton v-if="auth.isPlatformAdmin" block color="neutral" variant="ghost" to="/">{{ t('page.onboarding.toAdminDashboard') }}</UButton>
        <UButton block color="neutral" variant="ghost" icon="i-lucide-log-out" @click="logout">{{ t('userMenu.logout') }}</UButton>
      </div>
    </div>

    <CompanyCreateModal v-model:open="showCreate" @created="onCreated" />
  </UCard>
</template>
