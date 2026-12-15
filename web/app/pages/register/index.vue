<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'

definePageMeta({ layout: 'auth' })
useHead({ title: 'Daftar akun' })

const route = useRoute()
const { policy } = usePasswordPolicy()
const state = reactive({ email: '' })
const loading = ref(false)
const sent = ref(false)
const error = ref('')

function validate(s: typeof state): FormError[] {
  return /^\S+@\S+\.\S+$/.test(s.email.trim()) ? [] : [{ name: 'email', message: 'Email tidak valid' }]
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  error.value = ''
  loading.value = true
  try {
    await apiFetch('/api/v1/auth/register', {
      method: 'POST',
      body: {
        email: e.data.email.trim(),
        solution: typeof route.query.solution === 'string' ? route.query.solution : '',
      },
    })
    sent.value = true
  } catch (err) {
    error.value = (err as { message?: string }).message || 'Pendaftaran gagal'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">Daftar akun</h1>
        <p class="text-sm text-muted">Kami kirim tautan ke email kamu untuk menyelesaikan pendaftaran.</p>
      </div>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <UAlert
        v-if="!policy.registration_open"
        color="warning"
        variant="subtle"
        icon="i-lucide-lock"
        title="Pendaftaran tidak dibuka"
        description="Hubungi admin company atau admin platform untuk mendapatkan akun."
      />
      <UAlert
        v-else-if="sent"
        color="success"
        variant="subtle"
        icon="i-lucide-mail-check"
        title="Periksa email kamu"
        description="Buka tautan di email untuk mengisi nama dan password. Tautan berlaku 24 jam."
      />
      <UForm v-else :state="state" :validate="validate" :validate-on="['blur']" class="space-y-4" @submit="onSubmit">
        <UFormField label="Email" name="email">
          <UInput v-model="state.email" type="email" autocomplete="email" placeholder="nama@perusahaan.com" class="w-full" autofocus />
        </UFormField>
        <UButton type="submit" block size="lg" :loading="loading">Kirim tautan</UButton>
      </UForm>

      <p class="text-center text-sm"><ULink to="/login" class="text-primary">Sudah punya akun? Masuk</ULink></p>
    </div>
  </UCard>
</template>
