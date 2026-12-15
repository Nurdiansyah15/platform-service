<script setup lang="ts">
definePageMeta({ layout: 'auth' })
useHead({ title: 'Verifikasi email' })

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
    error.value = (err as { message?: string }).message || 'Verifikasi gagal'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <h1 class="text-center text-xl font-semibold text-highlighted">Verifikasi email</h1>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />
      <UAlert v-if="done" color="success" variant="subtle" icon="i-lucide-circle-check" title="Email terverifikasi" />
      <UAlert v-else-if="!token" color="warning" variant="subtle" icon="i-lucide-link-2-off" title="Tautan tidak lengkap" description="Buka tautan langsung dari email." />
      <UButton v-else block size="lg" :loading="loading" @click="verify">Verifikasi email saya</UButton>

      <UButton v-if="done && returnUrl" :to="returnUrl" external block size="lg">Kembali ke aplikasi</UButton>
      <p class="text-center text-sm"><ULink to="/" class="text-primary">Buka console</ULink></p>
    </div>
  </UCard>
</template>
