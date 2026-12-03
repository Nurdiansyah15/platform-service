<script setup lang="ts">
import type { IdentifierForm } from '~/utils/identifier'

// Input email, telepon, dan username di dalam UForm.
defineProps<{ state: IdentifierForm }>()
</script>

<template>
  <!-- eslint-disable vue/no-mutating-props -- state reactive milik UForm induk -->
  <p class="text-sm text-muted">Isi minimal satu; semuanya bisa dipakai untuk masuk dan tidak boleh sama dengan akun lain.</p>
  <UFormField label="Email" name="email" help="Dipakai untuk reset password.">
    <UInput v-model="state.email" type="email" autocomplete="off" placeholder="budi@perusahaan.com" class="w-full" />
  </UFormField>
  <div class="grid gap-4 sm:grid-cols-2">
    <UFormField label="Nomor telepon" name="phone">
      <UInput v-model="state.phone" type="tel" autocomplete="off" placeholder="081234567890" class="w-full" />
    </UFormField>
    <UFormField label="Username" name="username">
      <UInput v-model="state.username" autocomplete="off" autocapitalize="none" placeholder="budi.s" class="w-full" />
    </UFormField>
  </div>
</template>
