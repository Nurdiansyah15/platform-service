<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'

definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.register.title') })

const route = useRoute()
const { policy } = usePasswordPolicy()
const state = reactive({ email: '' })
const loading = ref(false)
const sent = ref(false)
const error = ref('')

function validate(s: typeof state): FormError[] {
  return /^\S+@\S+\.\S+$/.test(s.email.trim()) ? [] : [{ name: 'email', message: t('page.register.emailInvalid') }]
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
    error.value = (err as { message?: string }).message || t('page.register.failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">{{ t('page.register.title') }}</h1>
        <p class="text-sm text-muted">{{ t('page.register.description') }}</p>
      </div>

      <UAlert v-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <UAlert
        v-if="!policy.registration_open"
        color="warning"
        variant="subtle"
        icon="i-lucide-lock"
        :title="t('page.register.closedTitle')"
        :description="t('page.register.closedDescription')"
      />
      <UAlert
        v-else-if="sent"
        color="success"
        variant="subtle"
        icon="i-lucide-mail-check"
        :title="t('page.auth.checkEmail')"
        :description="t('page.register.sentDescription')"
      />
      <UForm v-else :state="state" :validate="validate" :validate-on="['blur']" class="space-y-4" @submit="onSubmit">
        <UFormField label="Email" name="email">
          <UInput v-model="state.email" type="email" autocomplete="email" :placeholder="t('page.auth.emailPlaceholder')" class="w-full" autofocus />
        </UFormField>
        <UButton type="submit" block size="lg" :loading="loading">{{ t('page.auth.sendLink') }}</UButton>
      </UForm>

      <p class="text-center text-sm"><ULink to="/login" class="text-primary">{{ t('page.register.haveAccount') }}</ULink></p>
    </div>
  </UCard>
</template>
