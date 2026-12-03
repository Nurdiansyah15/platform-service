<script setup lang="ts">
import type { ActivationResponse } from '~/types/api'

// Tautan aktivasi akun baru; delivery link hanya tampil sekali.
defineProps<{ open: boolean; activation: ActivationResponse & { name: string } }>()
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <UModal :open="open" title="Aktivasi akun" :description="`Untuk ${activation.name}`" :dismissible="!activation.link" @update:open="emit('close')">
    <template #body>
      <div v-if="activation.link" class="space-y-4">
        <UAlert
          color="warning"
          variant="subtle"
          icon="i-lucide-link"
          title="Salin dan sampaikan tautan ini"
          :description="`Hanya tampil sekali dan berlaku sampai ${formatDateTime(activation.expires_at)}. User membuat password-nya sendiri lewat tautan ini.`"
        />
        <div class="flex items-center rounded-md border border-default px-3 py-2">
          <CopyText :value="activation.link" mono />
        </div>
      </div>
      <UAlert v-else color="success" variant="subtle" icon="i-lucide-mail-check" title="Tautan aktivasi dikirim ke email user" />
    </template>
    <template #footer>
      <div class="flex w-full justify-end">
        <UButton @click="emit('close')">Selesai</UButton>
      </div>
    </template>
  </UModal>
</template>
