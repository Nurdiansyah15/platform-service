<script setup lang="ts">
import type { AppError, AuthorizeRequest, AuthorizeResponse } from '~/types/api'

// SSO console → solution (authorization code + PKCE). Solution mengarahkan user ke sini;
// console (sudah login) menerbitkan kode sekali pakai lalu mengembalikan user ke
// redirect_uri solution. Saat gagal, user TIDAK diarahkan ke redirect_uri.
definePageMeta({ layout: 'auth' })
const { t } = useI18n()
useHead({ title: () => t('page.authorize.title') })

const auth = useAuthStore()
const route = useRoute()
const api = useApi()

const q = (k: string) => (typeof route.query[k] === 'string' ? (route.query[k] as string) : '')
const params = computed(() => ({
  solution: q('solution'),
  redirect_uri: q('redirect_uri'),
  code_challenge: q('code_challenge'),
  code_challenge_method: q('code_challenge_method') || 'S256',
  state: q('state'),
  company_id: q('company_id'),
}))

const missing = computed(() => !params.value.solution || !params.value.redirect_uri || !params.value.code_challenge)
const error = ref('')
// Company yang wajib berlangganan lebih dulu (SUBSCRIPTION_REQUIRED).
const unsubscribedId = ref<string | null>(null)
const busyId = ref<string | null>(null)
const redirecting = ref(false)

// Pemilih company hanya bila solution tidak menentukan company, console belum punya
// company aktif, dan user punya lebih dari satu company.
const needsPicker = computed(() =>
  !params.value.company_id && !auth.activeCompanyId && auth.companies.length > 1)

// Skema aplikasi native (mis. id.contoh.app:/callback) dapat didaftarkan aplikasi lain di perangkat.
// Karena itu user mengonfirmasi dulu (RFC 8252 §8.6); browser pun mewajibkan klik untuk membukanya.
const isNative = computed(() => !/^https?:/i.test(params.value.redirect_uri))
const needsConfirm = ref(false)

async function authorize(companyId?: string) {
  error.value = ''
  unsubscribedId.value = null
  busyId.value = companyId ?? 'auto'
  const p = params.value
  const body: AuthorizeRequest = {
    solution: p.solution,
    redirect_uri: p.redirect_uri,
    code_challenge: p.code_challenge,
    code_challenge_method: p.code_challenge_method as 'S256',
    state: p.state || undefined,
    company_id: companyId || p.company_id || undefined,
  }
  try {
    const res = await api.post<AuthorizeResponse>('/api/v1/auth/authorize', body)
    redirecting.value = true
    needsConfirm.value = false
    window.location.replace(res.data.redirect_to)
  } catch (err) {
    if ((err as Partial<AppError>).code === 'SUBSCRIPTION_REQUIRED') {
      unsubscribedId.value = body.company_id ?? auth.activeCompanyId ?? (auth.companies.length === 1 ? auth.companies[0]!.id : null)
    }
    error.value = (err as { message?: string }).message || t('page.authorize.failed')
  } finally {
    busyId.value = null
  }
}

async function openSubscriptions() {
  const id = unsubscribedId.value!
  busyId.value = 'subscriptions'
  try {
    // Halaman company memerlukan company itu sebagai company aktif console.
    if (id !== auth.activeCompanyId && !auth.isPlatformAdmin) await auth.switchCompany(id)
    await navigateTo({ path: `/companies/${id}/subscriptions`, query: { solution: params.value.solution } })
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.authorize.openSubscriptionsFailed')
  } finally {
    busyId.value = null
  }
}

onMounted(async () => {
  if (missing.value) return
  if (!params.value.company_id && !auth.activeCompanyId) await auth.loadCompanies()
  if (needsPicker.value) return
  if (isNative.value) needsConfirm.value = true
  else await authorize()
})
</script>

<template>
  <UCard class="shadow-lg" :ui="{ body: 'p-6 sm:p-8' }">
    <div class="space-y-6">
      <div class="space-y-1 text-center">
        <h1 class="text-xl font-semibold text-highlighted">{{ t('page.authorize.title') }}</h1>
        <i18n-t keypath="page.authorize.signedInAs" tag="p" class="text-sm text-muted" scope="global">
          <template #identifier><span class="font-medium text-highlighted">{{ identifierOf(auth.user) }}</span></template>
        </i18n-t>
      </div>

      <UAlert
        v-if="missing"
        color="error"
        variant="subtle"
        icon="i-lucide-circle-alert"
        :title="t('page.authorize.missingTitle')"
        :description="t('page.authorize.missingDescription')"
      />
      <UAlert v-else-if="error" color="error" variant="subtle" icon="i-lucide-circle-alert" :title="error" />

      <div v-if="!missing && needsPicker && !redirecting" class="space-y-2">
        <p class="text-sm text-muted">{{ t('page.authorize.pickCompany') }}</p>
        <button
          v-for="c in auth.companies"
          :key="c.id"
          type="button"
          class="flex w-full items-center gap-3 rounded-lg border border-default p-3 text-left transition hover:border-primary hover:bg-primary/5 disabled:opacity-60"
          :disabled="!!busyId"
          @click="authorize(c.id)"
        >
          <UAvatar :text="initials(c.name)" class="rounded-md" />
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium text-highlighted">{{ c.name }}</span>
            <span class="block truncate text-xs text-muted">{{ c.slug }}</span>
          </span>
          <UBadge v-if="c.is_last" :label="t('page.auth.lastUsed')" color="neutral" variant="soft" size="sm" />
          <UIcon v-if="busyId === c.id" name="i-lucide-loader-circle" class="size-5 animate-spin text-muted" />
          <UIcon v-else name="i-lucide-chevron-right" class="size-5 text-dimmed" />
        </button>
      </div>
      <div v-else-if="!missing && needsConfirm" class="space-y-3">
        <UAlert
          color="neutral"
          variant="subtle"
          icon="i-lucide-smartphone"
          :title="t('page.authorize.confirmTitle')"
          :description="t('page.authorize.confirmDescription', { solution: params.solution })"
        />
        <UButton block size="lg" :loading="!!busyId" @click="authorize()">{{ t('page.authorize.continue') }}</UButton>
        <UButton block color="neutral" variant="ghost" to="/">{{ t('common.cancel') }}</UButton>
      </div>
      <div v-else-if="!missing && !error && redirecting && isNative" class="space-y-2 py-4 text-center text-sm text-muted">
        <p>{{ t('page.authorize.returningNative') }}</p>
      </div>
      <div v-else-if="!missing && !error" class="flex items-center justify-center gap-2 py-4 text-sm text-muted">
        <UIcon name="i-lucide-loader-circle" class="size-5 animate-spin" />
        {{ t('page.authorize.redirecting') }}
      </div>

      <div v-if="missing || error" class="space-y-2">
        <UButton v-if="unsubscribedId" block icon="i-lucide-credit-card" :loading="busyId === 'subscriptions'" @click="openSubscriptions">
          {{ t('page.authorize.viewSubscriptions') }}
        </UButton>
        <UButton v-if="error && !missing" block :variant="unsubscribedId ? 'outline' : 'solid'" icon="i-lucide-rotate-cw" @click="authorize()">{{ t('common.retry') }}</UButton>
        <UButton block color="neutral" variant="ghost" to="/">{{ t('page.auth.backToConsole') }}</UButton>
      </div>
    </div>
  </UCard>
</template>
