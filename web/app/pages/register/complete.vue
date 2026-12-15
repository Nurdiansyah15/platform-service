<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { AppError } from '~/types/api'

definePageMeta({ layout: 'auth' })
useHead({ title: 'Selesaikan pendaftaran' })

const token = useLinkToken()
const policy = usePasswordPolicy()
const state = reactive({ name: '', password: '', confirm: '' })
const loading = ref(false)
const done = ref<{ email: string; return_url: string | null } | null>(null)
const error = ref('')

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: 'Nama wajib diisi' })
  const weak = policy.check(s.password)
  if (weak) errors.push({ name: 'password', message: weak })
  if (s.confirm !== s.password) errors.push({ name: 'confirm', message: 'Konfirmasi tidak sama' })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  error.value = ''
  loading.value = true
  try {
    const res = await apiFetch<{ email: string; return_url: string | null }>('/api/v1/auth/register/complete', {
      method: 'POST',
      body: { token: token.value, name: e.data.name.trim(), password: e.data.password },
    })
    done.value = res.data
  } catch (err) {
    const appErr = err as AppError
    error.value = appErr.message || 'Pendaftaran gagal'
    if (appErr.status === 400) token.value = ''
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <h1 class="text-center text-xl font-semibold text-highlighted">Selesaikan pendaftaran</h1>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <template v-if="done">
        <UAlert
          color="success"
          variant="subtle"
          icon="i-lucide-circle-check"
          title="Akun dibuat"
          :description="`Masuk dengan ${done.email} dan password yang baru kamu buat.`"
        />
        <UButton v-if="done.return_url" :to="done.return_url" external block size="lg">Kembali ke aplikasi</UButton>
        <UButton to="/login" block size="lg" :variant="done.return_url ? 'outline' : 'solid'">Masuk ke console</UButton>
      </template>

      <template v-else-if="!token">
        <UAlert
          v-if="!error"
          color="warning"
          variant="subtle"
          icon="i-lucide-link-2-off"
          title="Tautan tidak lengkap"
          description="Buka tautan langsung dari email, atau daftar ulang."
        />
        <UButton to="/register" block size="lg">Daftar ulang</UButton>
      </template>

      <UForm v-else :state="state" :validate="validate" :validate-on="['blur']" class="space-y-4" @submit="onSubmit">
        <UFormField label="Nama" name="name">
          <UInput v-model="state.name" autocomplete="name" class="w-full" autofocus />
        </UFormField>
        <UFormField label="Password" name="password" :help="policy.hint.value">
          <UInput v-model="state.password" type="password" autocomplete="new-password" class="w-full" />
        </UFormField>
        <UFormField label="Ulangi password" name="confirm">
          <UInput v-model="state.confirm" type="password" autocomplete="new-password" class="w-full" />
        </UFormField>
        <UButton type="submit" block size="lg" :loading="loading">Buat akun</UButton>
      </UForm>
    </div>
  </UCard>
</template>
