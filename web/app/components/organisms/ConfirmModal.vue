<script setup lang="ts">
const props = defineProps<{
  title: string
  description?: string
  confirmLabel?: string
  danger?: boolean
  typeToConfirm?: string
}>()
const emit = defineEmits<{ close: [value: boolean] }>()

const { t } = useI18n()
const typed = ref('')
const canConfirm = computed(() => !props.typeToConfirm || typed.value.trim() === props.typeToConfirm)
</script>

<template>
  <UModal :title="title" :description="description" :close="false" @update:open="(v: boolean) => !v && emit('close', false)">
    <template v-if="typeToConfirm" #body>
      <UFormField :label="t('confirmModal.typeToConfirm', { value: typeToConfirm })">
        <UInput v-model="typed" class="w-full" autofocus @keydown.enter="canConfirm && emit('close', true)" />
      </UFormField>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton color="neutral" variant="ghost" @click="emit('close', false)">{{ t('common.cancel') }}</UButton>
        <UButton :color="danger ? 'error' : 'primary'" :disabled="!canConfirm" @click="emit('close', true)">
          {{ confirmLabel ?? t('confirmModal.continue') }}
        </UButton>
      </div>
    </template>
  </UModal>
</template>
