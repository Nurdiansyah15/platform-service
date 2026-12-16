<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { AppError } from '~/types/api'

definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.resetPassword.title') })

const auth = useAuthStore()
const token = useLinkToken()
const policy = usePasswordPolicy()
const state = reactive({ next: '', confirm: '' })
const loading = ref(false)
const done = ref(false)
const returnUrl = ref<string | null>(null)
const error = ref('')

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  const weak = policy.check(s.next)
  if (weak) errors.push({ name: 'next', message: weak })
  if (s.confirm !== s.next) errors.push({ name: 'confirm', message: t('page.auth.confirmMismatch') })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  error.value = ''
  loading.value = true
  try {
    const res = await apiFetch<{ return_url: string | null }>('/api/v1/auth/password/reset', {
      method: 'POST',
      body: { token: token.value, new_password: e.data.next },
    })
    returnUrl.value = res.data.return_url
    done.value = true
    // Semua sesi akun dicabut server, termasuk bila browser ini sedang login.
    auth.clear()
  } catch (err) {
    const appErr = err as AppError
    error.value = appErr.message || t('page.resetPassword.failed')
    if (appErr.status === 400) token.value = ''
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <h1 class="text-center text-xl font-semibold text-highlighted">{{ t('page.resetPassword.title') }}</h1>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <template v-if="done">
        <UAlert
          color="success"
          variant="subtle"
          icon="i-lucide-circle-check"
          :title="t('page.auth.passwordChanged')"
          :description="t('page.resetPassword.doneDescription')"
        />
        <UButton v-if="returnUrl" :to="returnUrl" external block size="lg">{{ t('page.auth.backToApp') }}</UButton>
        <UButton to="/login" block size="lg" :variant="returnUrl ? 'outline' : 'solid'">{{ t('page.auth.signInToConsole') }}</UButton>
      </template>

      <template v-else-if="!token">
        <UAlert
          v-if="!error"
          color="warning"
          variant="subtle"
          icon="i-lucide-link-2-off"
          :title="t('page.auth.linkIncomplete')"
          :description="t('page.resetPassword.linkIncompleteDescription')"
        />
        <UButton to="/forgot-password" block size="lg">{{ t('page.resetPassword.requestNewLink') }}</UButton>
      </template>

      <UForm v-else :state="state" :validate="validate" :validate-on="['blur']" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('page.auth.newPassword')" name="next" :help="policy.hint.value">
          <UInput v-model="state.next" type="password" autocomplete="new-password" class="w-full" autofocus />
        </UFormField>
        <UFormField :label="t('page.auth.repeatNewPassword')" name="confirm">
          <UInput v-model="state.confirm" type="password" autocomplete="new-password" class="w-full" />
        </UFormField>
        <UButton type="submit" block size="lg" :loading="loading">{{ t('page.resetPassword.submit') }}</UButton>
      </UForm>
    </div>
  </UCard>
</template>
