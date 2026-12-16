<script setup lang="ts">
import type { InvitationResponse } from '~/types/api'

// Undangan menjadi anggota company; bisa dibuka tanpa company aktif.
definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.invitations.title') })

const auth = useAuthStore()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const items = ref<InvitationResponse[]>([])
const loading = ref(true)
const error = ref('')
const busyId = ref<string | null>(null)

async function load() {
  loading.value = true
  error.value = ''
  try {
    items.value = (await api.get<InvitationResponse[]>('/api/v1/auth/invitations')).data
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.invitations.loadFailed')
  } finally {
    loading.value = false
  }
}

async function accept(inv: InvitationResponse) {
  busyId.value = inv.company.id
  try {
    await api.post(`/api/v1/auth/invitations/${inv.company.id}/accept`)
    toast.add({ title: t('page.invitations.joined', { name: inv.company.name }), color: 'success' })
    await auth.loadCompanies()
    await auth.switchCompany(inv.company.id)
    await navigateTo('/')
  } catch (err) {
    toastError(err, t('page.invitations.acceptFailed'))
    await load()
  } finally {
    busyId.value = null
  }
}

async function decline(inv: InvitationResponse) {
  const ok = await confirm({
    title: t('page.invitations.declineTitle', { name: inv.company.name }),
    description: t('page.invitations.declineDescription'),
    confirmLabel: t('page.invitations.decline'),
    danger: true,
  })
  if (!ok) return
  busyId.value = inv.company.id
  try {
    await api.post(`/api/v1/auth/invitations/${inv.company.id}/decline`)
    toast.add({ title: t('page.invitations.declined'), color: 'success' })
  } catch (err) {
    toastError(err)
  } finally {
    busyId.value = null
    await load()
  }
}

onMounted(load)
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">{{ t('page.invitations.title') }}</h1>
        <p class="text-sm text-muted">{{ t('page.invitations.description') }}</p>
      </div>

      <UAlert v-if="error" color="error" variant="subtle" :title="error"
        :actions="[{ label: t('common.retry'), color: 'neutral', variant: 'outline', onClick: load }]" />
      <USkeleton v-else-if="loading && !items.length" class="h-20 w-full" />
      <UEmpty v-else-if="!items.length" icon="i-lucide-mail-open" :title="t('page.invitations.empty')" variant="naked" />
      <ul v-else class="space-y-2">
        <li v-for="inv in items" :key="inv.company.id" class="space-y-3 rounded-lg border border-default p-3">
          <div>
            <p class="font-medium text-highlighted">{{ inv.company.name }}</p>
            <p class="text-xs text-muted">
              <template v-if="inv.invited_by">{{ t('page.invitations.invitedBy', { name: inv.invited_by }) }}</template>
              <template v-if="inv.expires_at"><template v-if="inv.invited_by"> · </template>{{ t(inv.expired ? 'page.invitations.expiredOn' : 'page.invitations.validUntil', { date: formatDate(inv.expires_at) }) }}</template>
            </p>
            <p v-if="inv.expired" class="text-xs text-warning">{{ t('page.invitations.expiredHint') }}</p>
          </div>
          <div class="flex justify-end gap-2">
            <UButton color="neutral" variant="ghost" :disabled="!!busyId" @click="decline(inv)">{{ t('page.invitations.decline') }}</UButton>
            <UButton :disabled="inv.expired || !!busyId" :loading="busyId === inv.company.id" @click="accept(inv)">{{ t('page.invitations.accept') }}</UButton>
          </div>
        </li>
      </ul>

      <UButton block color="neutral" variant="ghost" to="/">{{ t('page.auth.backToConsole') }}</UButton>
    </div>
  </UCard>
</template>
