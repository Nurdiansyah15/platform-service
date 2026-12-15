<script setup lang="ts">
import type { IdentifierForm } from '~/utils/identifier'

// Input email, telepon, dan username di dalam UForm.
defineProps<{ state: IdentifierForm }>()
const { t } = useI18n()
</script>

<template>
  <!-- eslint-disable vue/no-mutating-props -- state reactive milik UForm induk -->
  <p class="text-sm text-muted">{{ t('identifierFields.intro') }}</p>
  <UFormField :label="t('identifierFields.email.label')" name="email" :help="t('identifierFields.email.help')">
    <UInput v-model="state.email" type="email" autocomplete="off" :placeholder="t('identifierFields.email.placeholder')" class="w-full" />
  </UFormField>
  <div class="grid gap-4 sm:grid-cols-2">
    <UFormField :label="t('identifierFields.phone.label')" name="phone">
      <UInput v-model="state.phone" type="tel" autocomplete="off" placeholder="081234567890" class="w-full" />
    </UFormField>
    <UFormField :label="t('identifierFields.username.label')" name="username">
      <UInput v-model="state.username" autocomplete="off" autocapitalize="none" placeholder="budi.s" class="w-full" />
    </UFormField>
  </div>
</template>
