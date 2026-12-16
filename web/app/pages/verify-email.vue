<script setup lang="ts">
definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.verifyEmail.title') })

const auth = useAuthStore()
const token = useLinkToken()
const loading = ref(false)
const done = ref(false)
const returnUrl = ref<string | null>(null)
const error = ref('')

// Butuh klik: pemindai tautan di server email tidak boleh menghabiskan token sekali pakai.
async function verify() {
  error.value = ''
  loading.value = true
  try {
    const res = await apiFetch<{ return_url: string | null }>('/api/v1/auth/email/verify', { method: 'POST', body: { token: token.value } })
    returnUrl.value = res.data.return_url
    done.value = true
    if (auth.isAuthenticated) await auth.loadMe().catch(() => {})
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.verifyEmail.failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <h1 class="text-center text-xl font-semibold text-highlighted">{{ t('page.verifyEmail.title') }}</h1>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />
      <UAlert v-if="done" color="success" variant="subtle" icon="i-lucide-circle-check" :title="t('page.verifyEmail.verified')" />
      <UAlert v-else-if="!token" color="warning" variant="subtle" icon="i-lucide-link-2-off" :title="t('page.auth.linkIncomplete')" :description="t('page.verifyEmail.linkIncompleteDescription')" />
      <UButton v-else block size="lg" :loading="loading" @click="verify">{{ t('page.verifyEmail.submit') }}</UButton>

      <UButton v-if="done && returnUrl" :to="returnUrl" external block size="lg">{{ t('page.auth.backToApp') }}</UButton>
      <p class="text-center text-sm"><ULink to="/" class="text-primary">{{ t('page.verifyEmail.openConsole') }}</ULink></p>
    </div>
  </UCard>
</template>
