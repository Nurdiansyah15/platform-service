<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { UpdateMeRequest, UpdateMeResponse } from '~/types/api'

const auth = useAuthStore()
const api = useApi()
const toast = useToast()
const colorMode = useColorMode()
const { toastError, fieldErrors } = useApiError()
const pwForm = useTemplateRef('pwForm')

const profile = reactive({ name: auth.user?.name ?? '', phone: auth.user?.phone ?? '', username: auth.user?.username ?? '' })
const emailForm = reactive({ email: '', password: '' })
const savingEmail = ref(false)
const pendingEmail = ref('')
const savingName = ref(false)
const pw = reactive({ current: '', next: '', confirm: '' })
const savingPassword = ref(false)

const themes = [
  { label: 'Terang', value: 'light', icon: 'i-lucide-sun' },
  { label: 'Gelap', value: 'dark', icon: 'i-lucide-moon' },
  { label: 'Sistem', value: 'system', icon: 'i-lucide-monitor' },
]

async function update(body: UpdateMeRequest) {
  const res = await api.patch<UpdateMeResponse>('/api/v1/users/me', body)
  await auth.loadMe()
  return res.data
}

function profileChanges(p: typeof profile): UpdateMeRequest {
  const { phone, username } = changedIdentifiers({ email: '', phone: p.phone, username: p.username }, auth.user ?? {})
  return {
    ...(p.name.trim() !== auth.user?.name ? { name: p.name.trim() } : {}),
    ...(phone !== undefined ? { phone } : {}),
    ...(username !== undefined ? { username } : {}),
  }
}
const profileDirty = computed(() => !!profile.name.trim() && Object.keys(profileChanges(profile)).length > 0)

function validateProfile(s: typeof profile): FormError[] {
  return validateIdentifiers({ email: auth.user?.email ?? '', phone: s.phone, username: s.username })
}

async function saveEmail(e: FormSubmitEvent<typeof emailForm>) {
  savingEmail.value = true
  try {
    const res = await update({ email: e.data.email.trim(), current_password: e.data.password })
    pendingEmail.value = res.pending_email ?? ''
    emailForm.email = ''
    emailForm.password = ''
  } catch (err) {
    toastError(err, 'Gagal meminta ganti email')
  } finally {
    savingEmail.value = false
  }
}

async function saveName(e: FormSubmitEvent<typeof profile>) {
  savingName.value = true
  try {
    await update({ ...profileChanges(e.data) })
    Object.assign(profile, { phone: auth.user?.phone ?? '', username: auth.user?.username ?? '' })
    toast.add({ title: 'Profil diperbarui', color: 'success' })
  } catch (err) {
    toastError(err, 'Gagal memperbarui profil')
  } finally {
    savingName.value = false
  }
}

const policy = usePasswordPolicy()
const verifying = ref(false)

async function sendVerification() {
  verifying.value = true
  try {
    await api.post('/api/v1/users/me/email/verification')
    toast.add({ title: 'Tautan verifikasi dikirim', description: 'Periksa email kamu.', color: 'success' })
  } catch (err) {
    toastError(err, 'Gagal mengirim verifikasi')
  } finally {
    verifying.value = false
  }
}

function validatePw(s: typeof pw): FormError[] {
  const errors: FormError[] = []
  if (!s.current) errors.push({ name: 'current', message: 'Wajib diisi' })
  const weak = policy.check(s.next)
  if (weak) errors.push({ name: 'next', message: weak })
  if (s.confirm !== s.next) errors.push({ name: 'confirm', message: 'Konfirmasi tidak sama' })
  return errors
}

async function savePassword(e: FormSubmitEvent<typeof pw>) {
  savingPassword.value = true
  try {
    await update({ password: e.data.next, current_password: e.data.current })
    toast.add({ title: 'Password diganti', color: 'success' })
    pw.current = ''
    pw.next = ''
    pw.confirm = ''
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) pwForm.value?.setErrors(fields)
    else pwForm.value?.setErrors([{ name: 'current', message: (err as { message?: string }).message ?? 'Gagal' }])
  } finally {
    savingPassword.value = false
  }
}
</script>

<template>
  <AppPage title="Profil" narrow>
    <SectionCard title="Data diri" description="Email, nomor telepon, dan username bisa dipakai untuk masuk.">
      <UForm :state="profile" :validate="validateProfile" class="space-y-4" @submit="saveName">
        <UFormField label="Email">
          <UInput :model-value="auth.user?.email ?? 'Belum ada email'" disabled class="w-full" />
          <p v-if="auth.user?.email_verified_at" class="mt-1 flex items-center gap-1 text-xs text-success">
            <UIcon name="i-lucide-badge-check" class="size-3.5" /> Terverifikasi
          </p>
          <UButton v-else-if="auth.user?.email" class="mt-1" size="xs" variant="link" :loading="verifying" @click="sendVerification">
            Verifikasi email
          </UButton>
        </UFormField>
        <UFormField label="Nama" name="name" required>
          <UInput v-model="profile.name" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField label="Nomor telepon" name="phone">
            <UInput v-model="profile.phone" type="tel" placeholder="081234567890" class="w-full" />
          </UFormField>
          <UFormField label="Username" name="username">
            <UInput v-model="profile.username" autocapitalize="none" placeholder="budi.s" class="w-full" />
          </UFormField>
        </div>
        <UButton type="submit" :loading="savingName" :disabled="!profileDirty">
          Simpan
        </UButton>
      </UForm>
    </SectionCard>

    <SectionCard title="Ganti email" description="Email baru dipakai setelah kamu membuka tautan konfirmasi yang dikirim ke sana.">
      <UAlert
        v-if="pendingEmail"
        color="success"
        variant="subtle"
        icon="i-lucide-mail-check"
        title="Periksa email baru kamu"
        :description="`Buka tautan konfirmasi yang dikirim ke ${pendingEmail}.`"
        class="mb-4"
      />
      <UForm :state="emailForm" class="space-y-4" @submit="saveEmail">
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField label="Email baru" name="email" required>
            <UInput v-model="emailForm.email" type="email" autocomplete="off" class="w-full" />
          </UFormField>
          <UFormField label="Password saat ini" name="password" required>
            <UInput v-model="emailForm.password" type="password" autocomplete="current-password" class="w-full" />
          </UFormField>
        </div>
        <UButton type="submit" :loading="savingEmail" :disabled="!emailForm.email.trim() || !emailForm.password">Kirim tautan konfirmasi</UButton>
      </UForm>
    </SectionCard>

    <SectionCard title="Ganti password" :description="`${policy.hint.value} Perangkat lain otomatis keluar.`">
      <UForm ref="pwForm" :state="pw" :validate="validatePw" :validate-on="['blur']" class="space-y-4" @submit="savePassword">
        <UFormField label="Password saat ini" name="current" required>
          <UInput v-model="pw.current" type="password" autocomplete="current-password" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField label="Password baru" name="next" required>
            <UInput v-model="pw.next" type="password" autocomplete="new-password" class="w-full" />
          </UFormField>
          <UFormField label="Ulangi password baru" name="confirm" required>
            <UInput v-model="pw.confirm" type="password" autocomplete="new-password" class="w-full" />
          </UFormField>
        </div>
        <UButton type="submit" :loading="savingPassword">Ganti password</UButton>
      </UForm>
    </SectionCard>

    <SectionCard title="Tampilan" description="Tema console di perangkat ini.">
      <div class="flex flex-wrap gap-2">
        <UButton
          v-for="t in themes"
          :key="t.value"
          :icon="t.icon"
          :color="colorMode.preference === t.value ? 'primary' : 'neutral'"
          :variant="colorMode.preference === t.value ? 'soft' : 'outline'"
          @click="colorMode.preference = t.value"
        >
          {{ t.label }}
        </UButton>
      </div>
    </SectionCard>
  </AppPage>
</template>
