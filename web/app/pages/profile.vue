<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { UpdateMeRequest, UpdateMeResponse } from '~/types/api'

const { t } = useI18n()
const auth = useAuthStore()
const api = useApi()
const toast = useToast()
const colorMode = useColorMode()
const appLocale = useAppLocale()
const { toastError, fieldErrors } = useApiError()
const pwForm = useTemplateRef('pwForm')

const profile = reactive({ name: auth.user?.name ?? '', phone: auth.user?.phone ?? '', username: auth.user?.username ?? '' })
const emailForm = reactive({ email: '', password: '' })
const savingEmail = ref(false)
const pendingEmail = ref('')
const savingName = ref(false)
const pw = reactive({ current: '', next: '', confirm: '' })
const savingPassword = ref(false)

const themes = computed(() => [
  { label: t('page.profile.appearance.light'), value: 'light', icon: 'i-lucide-sun' },
  { label: t('page.profile.appearance.dark'), value: 'dark', icon: 'i-lucide-moon' },
  { label: t('page.profile.appearance.system'), value: 'system', icon: 'i-lucide-monitor' },
])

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
    toastError(err, t('page.profile.emailChangeFailed'))
  } finally {
    savingEmail.value = false
  }
}

async function saveName(e: FormSubmitEvent<typeof profile>) {
  savingName.value = true
  try {
    await update({ ...profileChanges(e.data) })
    Object.assign(profile, { phone: auth.user?.phone ?? '', username: auth.user?.username ?? '' })
    toast.add({ title: t('page.profile.updated'), color: 'success' })
  } catch (err) {
    toastError(err, t('page.profile.updateFailed'))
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
    toast.add({ title: t('page.profile.verificationSent'), description: t('page.profile.verificationSentDescription'), color: 'success' })
  } catch (err) {
    toastError(err, t('page.profile.verificationFailed'))
  } finally {
    verifying.value = false
  }
}

function validatePw(s: typeof pw): FormError[] {
  const errors: FormError[] = []
  if (!s.current) errors.push({ name: 'current', message: t('common.required') })
  const weak = policy.check(s.next)
  if (weak) errors.push({ name: 'next', message: weak })
  if (s.confirm !== s.next) errors.push({ name: 'confirm', message: t('page.auth.confirmMismatch') })
  return errors
}

async function savePassword(e: FormSubmitEvent<typeof pw>) {
  savingPassword.value = true
  try {
    await update({ password: e.data.next, current_password: e.data.current })
    toast.add({ title: t('page.auth.passwordChanged'), color: 'success' })
    pw.current = ''
    pw.next = ''
    pw.confirm = ''
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) pwForm.value?.setErrors(fields)
    else pwForm.value?.setErrors([{ name: 'current', message: (err as { message?: string }).message ?? t('page.profile.failed') }])
  } finally {
    savingPassword.value = false
  }
}
</script>

<template>
  <AppPage :title="t('page.profile.title')" narrow>
    <SectionCard :title="t('page.profile.personal.title')" :description="t('page.profile.personal.description')">
      <UForm :state="profile" :validate="validateProfile" class="space-y-4" @submit="saveName">
        <UFormField label="Email">
          <UInput :model-value="auth.user?.email ?? t('page.profile.personal.noEmail')" disabled class="w-full" />
          <p v-if="auth.user?.email_verified_at" class="mt-1 flex items-center gap-1 text-xs text-success">
            <UIcon name="i-lucide-badge-check" class="size-3.5" /> {{ t('page.profile.personal.verified') }}
          </p>
          <UButton v-else-if="auth.user?.email" class="mt-1" size="xs" variant="link" :loading="verifying" @click="sendVerification">
            {{ t('page.profile.personal.verifyEmail') }}
          </UButton>
        </UFormField>
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="profile.name" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('page.profile.personal.phone')" name="phone">
            <UInput v-model="profile.phone" type="tel" placeholder="081234567890" class="w-full" />
          </UFormField>
          <UFormField label="Username" name="username">
            <UInput v-model="profile.username" autocapitalize="none" :placeholder="t('page.profile.personal.usernamePlaceholder')" class="w-full" />
          </UFormField>
        </div>
        <UButton type="submit" :loading="savingName" :disabled="!profileDirty">
          {{ t('common.save') }}
        </UButton>
      </UForm>
    </SectionCard>

    <SectionCard :title="t('page.profile.email.title')" :description="t('page.profile.email.description')">
      <UAlert
        v-if="pendingEmail"
        color="success"
        variant="subtle"
        icon="i-lucide-mail-check"
        :title="t('page.profile.email.pendingTitle')"
        :description="t('page.profile.email.pendingDescription', { email: pendingEmail })"
        class="mb-4"
      />
      <UForm :state="emailForm" class="space-y-4" @submit="saveEmail">
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('page.profile.email.newEmail')" name="email" required>
            <UInput v-model="emailForm.email" type="email" autocomplete="off" class="w-full" />
          </UFormField>
          <UFormField :label="t('page.auth.currentPassword')" name="password" required>
            <UInput v-model="emailForm.password" type="password" autocomplete="current-password" class="w-full" />
          </UFormField>
        </div>
        <UButton type="submit" :loading="savingEmail" :disabled="!emailForm.email.trim() || !emailForm.password">{{ t('page.profile.email.submit') }}</UButton>
      </UForm>
    </SectionCard>

    <SectionCard :title="t('page.profile.password.title')" :description="t('page.profile.password.description', { hint: policy.hint.value })">
      <UForm ref="pwForm" :state="pw" :validate="validatePw" :validate-on="['blur']" class="space-y-4" @submit="savePassword">
        <UFormField :label="t('page.auth.currentPassword')" name="current" required>
          <UInput v-model="pw.current" type="password" autocomplete="current-password" class="w-full" />
        </UFormField>
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField :label="t('page.auth.newPassword')" name="next" required>
            <UInput v-model="pw.next" type="password" autocomplete="new-password" class="w-full" />
          </UFormField>
          <UFormField :label="t('page.auth.repeatNewPassword')" name="confirm" required>
            <UInput v-model="pw.confirm" type="password" autocomplete="new-password" class="w-full" />
          </UFormField>
        </div>
        <UButton type="submit" :loading="savingPassword">{{ t('page.profile.password.submit') }}</UButton>
      </UForm>
    </SectionCard>

    <SectionCard :title="t('page.profile.appearance.title')" :description="t('page.profile.appearance.description')">
      <div class="flex flex-wrap gap-2">
        <UButton
          v-for="theme in themes"
          :key="theme.value"
          :icon="theme.icon"
          :color="colorMode.preference === theme.value ? 'primary' : 'neutral'"
          :variant="colorMode.preference === theme.value ? 'soft' : 'outline'"
          @click="colorMode.preference = theme.value"
        >
          {{ theme.label }}
        </UButton>
      </div>
    </SectionCard>

    <SectionCard :title="t('page.profile.language.title')" :description="t('page.profile.language.description')">
      <div class="flex flex-wrap gap-2">
        <UButton
          v-for="option in appLocale.options"
          :key="option.code"
          icon="i-lucide-languages"
          :color="appLocale.locale.value === option.code ? 'primary' : 'neutral'"
          :variant="appLocale.locale.value === option.code ? 'soft' : 'outline'"
          @click="appLocale.setLocale(option.code)"
        >
          {{ option.label }}
        </UButton>
      </div>
    </SectionCard>
  </AppPage>
</template>
