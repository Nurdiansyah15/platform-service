<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { CompanyResponse, CompanyStatus } from '~/types/api'

const { t } = useI18n()
const ctx = useCompanyContext()
const perms = useCompanyPermissions()
const auth = useAuthStore()
const api = useApi()
const toast = useToast()
const { toastError, fieldErrors } = useApiError()
const { confirm } = useConfirm()
const formRef = useTemplateRef('formRef')

const state = reactive({ name: '', slug: '' })
const saving = ref(false)
const changingStatus = ref(false)

watch(ctx.company, (c) => {
  if (c) Object.assign(state, { name: c.name, slug: c.slug })
}, { immediate: true })

const dirty = computed(() => !!ctx.company.value
  && (state.name.trim() !== ctx.company.value.name || state.slug !== ctx.company.value.slug))

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!s.name.trim()) errors.push({ name: 'name', message: t('page.companySettings.validation.nameRequired') })
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(s.slug)) errors.push({ name: 'slug', message: t('page.companySettings.validation.slugFormat') })
  return errors
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  if (!ctx.company.value) return
  saving.value = true
  try {
    const body: Record<string, string> = {}
    if (e.data.name.trim() !== ctx.company.value.name) body.name = e.data.name.trim()
    if (e.data.slug !== ctx.company.value.slug) body.slug = e.data.slug
    const res = await api.patch<CompanyResponse>(`/api/v1/companies/${ctx.companyId.value}`, body)
    ctx.setCompany(res.data)
    await auth.loadCompanies()
    toast.add({ title: t('page.companySettings.toast.updated'), color: 'success' })
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('page.companySettings.toast.updateFailed'))
  } finally {
    saving.value = false
  }
}

const statusActions = computed<{ status: CompanyStatus; label: string; description: string; color: 'success' | 'warning' | 'error' }[]>(() => [
  { status: 'active', label: t('page.companySettings.status.activate.label'), description: t('page.companySettings.status.activate.description'), color: 'success' },
  { status: 'suspended', label: t('page.companySettings.status.suspend.label'), description: t('page.companySettings.status.suspend.description'), color: 'warning' },
  { status: 'closed', label: t('page.companySettings.status.close.label'), description: t('page.companySettings.status.close.description'), color: 'error' },
])

async function changeStatus(next: CompanyStatus) {
  const c = ctx.company.value
  if (!c) return
  const meta = statusActions.value.find(a => a.status === next)!
  const ok = await confirm({
    title: t('page.companySettings.confirm.statusTitle', { action: meta.label, name: c.name }),
    description: meta.description,
    confirmLabel: meta.label,
    danger: next !== 'active',
    typeToConfirm: next === 'closed' ? c.slug : undefined,
  })
  if (!ok) return
  changingStatus.value = true
  try {
    const res = await api.patch<CompanyResponse>(`/api/v1/companies/${c.id}`, { status: next })
    ctx.setCompany(res.data)
    toast.add({ title: t('page.companySettings.toast.statusChanged', { status: statusMeta(next).label }), color: 'success' })
  } catch (err) {
    toastError(err)
  } finally {
    changingStatus.value = false
  }
}
</script>

<template>
  <CompanyPage :title="t('nav.settings')" :section="{ label: t('nav.settings'), to: `/companies/${ctx.companyId.value}/settings` }" narrow>
    <SectionCard :title="t('page.companySettings.profile.title')" :description="t('page.companySettings.profile.description')">
      <UAlert
        v-if="!perms.can('company.manage')"
        color="neutral"
        variant="subtle"
        icon="i-lucide-lock"
        :title="t('page.companySettings.profile.readOnly')"
      />
      <UForm ref="formRef" :state="state" :validate="validate" :disabled="!perms.can('company.manage')" class="space-y-4" @submit="onSubmit">
        <UFormField :label="t('common.name')" name="name" required>
          <UInput v-model="state.name" class="w-full" />
        </UFormField>
        <UFormField label="Slug" name="slug" required :help="t('page.companySettings.profile.slugHelp')">
          <UInput v-model="state.slug" class="w-full" />
        </UFormField>
        <UButton type="submit" :loading="saving" :disabled="!dirty">{{ t('common.saveChanges') }}</UButton>
      </UForm>
    </SectionCard>

    <SectionCard
      v-if="auth.isPlatformAdmin && ctx.company.value"
      :title="t('page.companySettings.status.title')"
      :description="t('page.companySettings.status.description')"
    >
      <div class="flex items-center gap-2 text-sm">
        {{ t('page.companySettings.status.current') }} <StatusBadge :status="ctx.company.value.status" />
      </div>
      <ul class="divide-y divide-default rounded-lg border border-default">
        <li v-for="a in statusActions.filter(x => x.status !== ctx.company.value?.status)" :key="a.status" class="flex items-center justify-between gap-4 p-4">
          <div>
            <p class="text-sm font-medium text-highlighted">{{ a.label }}</p>
            <p class="text-sm text-muted">{{ a.description }}</p>
          </div>
          <UButton :color="a.color" variant="outline" :loading="changingStatus" @click="changeStatus(a.status)">{{ a.label }}</UButton>
        </li>
      </ul>
    </SectionCard>
    <i18n-t scope="global" v-else-if="ctx.company.value" keypath="page.companySettings.status.readOnly" tag="p" class="text-sm text-muted">
      <template #status><StatusBadge :status="ctx.company.value.status" /></template>
    </i18n-t>
  </CompanyPage>
</template>
