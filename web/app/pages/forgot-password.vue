<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'

definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.forgotPassword.title') })

const route = useRoute()
const state = reactive({ identifier: '' })
const loading = ref(false)
const sent = ref(false)
const error = ref('')

function validate(s: typeof state): FormError[] {
  return s.identifier.trim() ? [] : [{ name: 'identifier', message: t('common.required') }]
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
    error.value = (err as { message?: string }).message || t('page.forgotPassword.failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">{{ t('page.forgotPassword.title') }}</h1>
        <p class="text-sm text-muted">{{ t('page.forgotPassword.description') }}</p>
      </div>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <UAlert
        v-if="sent"
        color="success"
        variant="subtle"
        icon="i-lucide-mail-check"
        :title="t('page.auth.checkEmail')"
        :description="t('page.forgotPassword.sentDescription')"
      />
      <UForm v-else :state="state" :validate="validate" :validate-on="['blur']" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('page.auth.identifierLabel')" name="identifier" :help="t('page.forgotPassword.identifierHelp')">
          <UInput v-model="state.identifier" autocomplete="username" autocapitalize="none" :placeholder="t('page.auth.emailPlaceholder')" class="w-full" autofocus />
        </UFormField>
        <UButton type="submit" block size="lg" :loading="loading">{{ t('page.auth.sendLink') }}</UButton>
      </UForm>

      <p class="text-center text-sm"><ULink to="/login" class="text-primary">{{ t('page.forgotPassword.backToLogin') }}</ULink></p>
    </div>
  </UCard>
</template>
