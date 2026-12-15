<script setup lang="ts">
import type { ActivationResponse } from '~/types/api'

// Tautan aktivasi akun baru; delivery link hanya tampil sekali.
defineProps<{ open: boolean; activation: ActivationResponse & { name: string } }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
</script>

<template>
  <UModal :open="open" :title="t('activationModal.title')" :description="t('activationModal.for', { name: activation.name })" :dismissible="!activation.link" @update:open="emit('close')">
    <template #body>
      <div v-if="activation.link" class="space-y-4">
        <UAlert
          color="warning"
          variant="subtle"
          icon="i-lucide-link"
          :title="t('activationModal.copyTitle')"
          :description="t('activationModal.copyDescription', { expires: formatDateTime(activation.expires_at) })"
        />
        <div class="flex items-center rounded-md border border-default px-3 py-2">
          <CopyText :value="activation.link" mono />
        </div>
      </div>
      <UAlert v-else color="success" variant="subtle" icon="i-lucide-mail-check" :title="t('activationModal.emailed')" />
    </template>
    <template #footer>
      <div class="flex w-full justify-end">
        <UButton @click="emit('close')">{{ t('common.done') }}</UButton>
      </div>
    </template>
  </UModal>
</template>
