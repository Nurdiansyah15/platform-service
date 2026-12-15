<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'

definePageMeta({ layout: 'auth' })
useHead({ title: 'Lupa password' })

const route = useRoute()
const state = reactive({ identifier: '' })
const loading = ref(false)
const sent = ref(false)
const error = ref('')

function validate(s: typeof state): FormError[] {
  return s.identifier.trim() ? [] : [{ name: 'identifier', message: 'Wajib diisi' }]
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  error.value = ''
  loading.value = true
  try {
    await apiFetch('/api/v1/auth/password/forgot', {
      method: 'POST',
      body: {
        identifier: e.data.identifier.trim(),
        solution: typeof route.query.solution === 'string' ? route.query.solution : '',
      },
    })
    sent.value = true
  } catch (err) {
    error.value = (err as { message?: string }).message || 'Permintaan gagal'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">Lupa password</h1>
        <p class="text-sm text-muted">Kami kirim tautan untuk membuat password baru.</p>
      </div>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <UAlert
        v-if="sent"
        color="success"
        variant="subtle"
        icon="i-lucide-mail-check"
        title="Periksa email kamu"
        description="Bila akun itu ada dan punya email, tautan reset sudah dikirim. Tidak menerima email? Hubungi admin company kamu."
      />
      <UForm v-else :state="state" :validate="validate" :validate-on="['blur']" class="space-y-4" @submit="onSubmit">
        <UFormField label="Email, nomor telepon, atau username" name="identifier" help="Tautan selalu dikirim ke email akun.">
          <UInput v-model="state.identifier" autocomplete="username" autocapitalize="none" placeholder="nama@perusahaan.com" class="w-full" autofocus />
        </UFormField>
        <UButton type="submit" block size="lg" :loading="loading">Kirim tautan</UButton>
      </UForm>

      <p class="text-center text-sm"><ULink to="/login" class="text-primary">Kembali ke halaman masuk</ULink></p>
    </div>
  </UCard>
</template>
