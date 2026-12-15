<script setup lang="ts">
import type { FormError, FormSubmitEvent } from '@nuxt/ui'
import type { SolutionResponse, UpdateSolutionRequest } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()
const { t } = useI18n()

const state = reactive({ name: '', description: '' })
const saving = ref(false)

watch(ctx.solution, (s) => {
  if (s) Object.assign(state, { name: s.name, description: s.description ?? '' })
}, { immediate: true })

const dirty = computed(() => !!ctx.solution.value
  && (state.name.trim() !== ctx.solution.value.name || state.description.trim() !== (ctx.solution.value.description ?? '')))

function validate(s: typeof state): FormError[] {
  return s.name.trim() ? [] : [{ name: 'name', message: t('common.nameRequired') }]
}

// ── Tautan aplikasi (SSO) ──
const links = reactive({ launch_url: '', icon_url: '', redirect_uris: '' })
const savingLinks = ref(false)

const splitLines = (v: string) => v.split('\n').map(l => l.trim()).filter(Boolean)

watch(ctx.solution, (s) => {
  if (s) {
    Object.assign(links, {
      launch_url: s.launch_url ?? '',
      icon_url: s.icon_url ?? '',
      redirect_uris: (s.redirect_uris ?? []).join('\n'),
    })
  }
}, { immediate: true })

const linksDirty = computed(() => {
  const s = ctx.solution.value
  if (!s) return false
  return links.launch_url.trim() !== (s.launch_url ?? '')
    || links.icon_url.trim() !== (s.icon_url ?? '')
    || splitLines(links.redirect_uris).join('\n') !== (s.redirect_uris ?? []).join('\n')
})

// Harus sama dengan validasi API (ALLOW_PRIVATE_HTTP_APP_URLS): http ke IP privat hanya untuk dev via LAN.
const allowPrivateHttp = !!useRuntimeConfig().public.allowPrivateHttpAppUrls

function isPrivateIPv4(host: string) {
  const p = host.split('.').map(Number)
  if (p.length !== 4 || p.some(n => !Number.isInteger(n) || n < 0 || n > 255)) return false
  return p[0] === 10 || p[0] === 127 || (p[0] === 172 && p[1]! >= 16 && p[1]! <= 31) || (p[0] === 192 && p[1] === 168)
}

function isAppURL(v: string) {
  try {
    const u = new URL(v)
    if (u.protocol === 'https:') return true
    if (u.protocol !== 'http:') return false
    return ['localhost', '127.0.0.1'].includes(u.hostname) || (allowPrivateHttp && isPrivateIPv4(u.hostname))
  } catch {
    return false
  }
}

/** Skema aplikasi native reverse-domain, mis. id.contoh.app:/callback (aturan server yang sama). */
function isNativeURI(v: string) {
  return /^[a-z][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+:\/{1,2}[^/#\s]/.test(v)
}

function validateLinks(s: typeof links): FormError[] {
  const errors: FormError[] = []
  const msg = allowPrivateHttp
    ? t('page.adminSolution.validation.urlHttpsPrivate')
    : t('page.adminSolution.validation.urlHttps')
  if (s.launch_url.trim() && !isAppURL(s.launch_url.trim())) errors.push({ name: 'launch_url', message: msg })
  if (s.icon_url.trim() && !isAppURL(s.icon_url.trim())) errors.push({ name: 'icon_url', message: msg })
  const uris = splitLines(s.redirect_uris)
  if (uris.length > 10) errors.push({ name: 'redirect_uris', message: t('page.adminSolution.validation.maxRedirectUris') })
  else if (uris.some(u => (!isAppURL(u) && !isNativeURI(u)) || u.includes('#'))) errors.push({ name: 'redirect_uris', message: t('page.adminSolution.validation.noFragment', { msg }) })
  return errors
}

async function onSubmitLinks(e: FormSubmitEvent<typeof links>) {
  savingLinks.value = true
  try {
    await patch({
      launch_url: e.data.launch_url.trim(),
      icon_url: e.data.icon_url.trim(),
      redirect_uris: splitLines(e.data.redirect_uris),
    }, t('page.adminSolution.toast.linksUpdated'))
  } catch (err) {
    toastError(err, t('page.adminSolution.toast.linksUpdateFailed'))
  } finally {
    savingLinks.value = false
  }
}

async function patch(body: UpdateSolutionRequest, successTitle: string) {
  const res = await api.patch<SolutionResponse>(`/api/v1/solutions/${ctx.solutionId.value}`, body)
  ctx.setSolution(res.data)
  toast.add({ title: successTitle, color: 'success' })
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    await patch({ name: e.data.name.trim(), description: e.data.description.trim() }, t('page.adminSolution.toast.updated'))
  } catch (err) {
    toastError(err, t('page.adminSolution.toast.updateFailed'))
  } finally {
    saving.value = false
  }
}

async function setAutoSubscribe(v: boolean) {
  try {
    await patch({ auto_subscribe: v }, v ? t('page.adminSolution.toast.autoSubscribeOn') : t('page.adminSolution.toast.autoSubscribeOff'))
  } catch (err) {
    toastError(err)
  }
}

const isActive = computed(() => ctx.solution.value?.status === 'active')

async function toggleStatus() {
  const s = ctx.solution.value
  if (!s) return
  const deactivate = s.status === 'active'
  if (deactivate) {
    const ok = await confirm({
      title: t('page.adminSolution.confirm.deactivateTitle', { name: s.name }),
      description: t('page.adminSolution.confirm.deactivateDescription'),
      confirmLabel: t('page.adminSolution.status.deactivate'),
      danger: true,
      typeToConfirm: s.code,
    })
    if (!ok) return
  }
  try {
    await patch({ status: deactivate ? 'inactive' : 'active' }, deactivate ? t('page.adminSolution.toast.deactivated') : t('page.adminSolution.toast.activated'))
  } catch (err) {
    toastError(err)
  }
}
</script>

<template>
  <SolutionPage :title="ctx.solution.value?.name ?? t('page.adminSolution.fallbackTitle')" narrow>
    <template v-if="ctx.solution.value">
      <SectionCard :title="t('page.adminSolution.info.title')">
        <dl class="grid gap-4 text-sm sm:grid-cols-3">
          <div>
            <dt class="text-muted">{{ t('page.adminSolution.info.code') }}</dt>
            <dd class="mt-1"><CopyText :value="ctx.solution.value.code" mono /></dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('common.status') }}</dt>
            <dd class="mt-1"><StatusBadge :status="ctx.solution.value.status" /></dd>
          </div>
          <div>
            <dt class="text-muted">{{ t('page.adminSolution.info.catalogVersion') }}</dt>
            <dd class="mt-1 font-mono text-xs">{{ ctx.solution.value.permission_catalog_version ?? t('page.adminSolution.info.notSynced') }}</dd>
          </div>
        </dl>
      </SectionCard>

      <SectionCard :title="t('page.adminSolution.edit.title')">
        <UForm :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField :label="t('common.name')" name="name" required>
            <UInput v-model="state.name" class="w-full" />
          </UFormField>
          <UFormField :label="t('common.description')" name="description">
            <UTextarea v-model="state.description" :rows="3" class="w-full" />
          </UFormField>
          <UButton type="submit" :loading="saving" :disabled="!dirty">{{ t('common.saveChanges') }}</UButton>
        </UForm>
      </SectionCard>

      <SectionCard
        :title="t('page.adminSolution.links.title')"
        :description="t('page.adminSolution.links.description')"
      >
        <UForm :state="links" :validate="validateLinks" class="space-y-4" @submit="onSubmitLinks">
          <UFormField :label="t('page.adminSolution.links.launchUrl.label')" name="launch_url" :help="t('page.adminSolution.links.launchUrl.help')">
            <UInput v-model="links.launch_url" :placeholder="t('page.adminSolution.links.launchUrl.placeholder')" class="w-full" />
          </UFormField>
          <UFormField :label="t('page.adminSolution.links.iconUrl.label')" name="icon_url" :help="t('page.adminSolution.links.iconUrl.help')">
            <UInput v-model="links.icon_url" :placeholder="t('page.adminSolution.links.iconUrl.placeholder')" class="w-full" />
          </UFormField>
          <UFormField
            :label="t('page.adminSolution.links.redirectUris.label')"
            name="redirect_uris"
            :help="t('page.adminSolution.links.redirectUris.help')"
          >
            <UTextarea
              v-model="links.redirect_uris"
              :rows="3"
              :placeholder="t('page.adminSolution.links.redirectUris.placeholder')"
              class="w-full font-mono text-xs"
            />
          </UFormField>
          <UButton type="submit" :loading="savingLinks" :disabled="!linksDirty">{{ t('page.adminSolution.links.save') }}</UButton>
        </UForm>
      </SectionCard>

      <SectionCard :title="t('page.adminSolution.subscription.title')" :description="t('page.adminSolution.subscription.description')">
        <SolutionGateCard
          class="mb-6"
          :solution="ctx.solution.value!"
          @changed="(mode) => ctx.solution.value && ctx.setSolution({ ...ctx.solution.value, access_mode: mode })"
        />
        <USwitch
          :model-value="ctx.solution.value?.auto_subscribe"
          :label="t('page.adminSolution.subscription.autoSubscribe.label')"
          :description="t('page.adminSolution.subscription.autoSubscribe.description')"
          @update:model-value="setAutoSubscribe"
        />
      </SectionCard>

      <SectionCard
        :title="isActive ? t('page.adminSolution.status.deactivateTitle') : t('page.adminSolution.status.activateTitle')"
        :description="isActive
          ? t('page.adminSolution.status.deactivateDescription')
          : t('page.adminSolution.status.activateDescription')"
      >
        <template #actions>
          <UButton :color="isActive ? 'error' : 'success'" variant="outline" @click="toggleStatus">
            {{ isActive ? t('page.adminSolution.status.deactivate') : t('page.adminSolution.status.activate') }}
          </UButton>
        </template>
      </SectionCard>
    </template>
    <USkeleton v-else class="h-48 w-full" />
  </SolutionPage>
</template>
