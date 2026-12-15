<script setup lang="ts">
import type { SolutionResponse, SubscriptionResponse } from '~/types/api'

// Tidak ada halaman daftar: langsung ke detail langganan satu solution (pindah solution lewat tab).
// Urutan pilihan: ?solution= (id atau code) → solution yang sedang dilanggan → solution aktif pertama.
const { t } = useI18n()
const ctx = useCompanyContext()
const auth = useAuthStore()
const api = useApi()
const fetchAll = useFetchAll()
const route = useRoute()

const empty = ref(false)
const error = ref('')

const LIVE = ['trialing', 'active', 'past_due']

watch([ctx.companyId, ctx.canAccess], async () => {
  if (!ctx.canAccess.value) return
  error.value = ''
  try {
    const [all, subs] = await Promise.all([
      fetchAll<SolutionResponse>('/api/v1/solutions', { status: 'active' }),
      api.get<SubscriptionResponse[]>(`/api/v1/companies/${ctx.companyId.value}/subscriptions`, { query: { limit: 100 } }),
    ])
    const solutions = all.filter(s => s.id !== auth.solution?.id)
    const wanted = typeof route.query.solution === 'string' ? route.query.solution : ''
    const target = solutions.find(s => wanted && (s.id === wanted || s.code === wanted))
      ?? solutions.find(s => subs.data.some(x => x.solution_id === s.id && LIVE.includes(x.status)))
      ?? solutions[0]
    if (!target) {
      empty.value = true
      return
    }
    await navigateTo(`/companies/${ctx.companyId.value}/subscriptions/${target.id}`, { replace: true })
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.companySubscriptions.loadFailed')
  }
}, { immediate: true })
</script>

<template>
  <CompanyPage :title="t('nav.subscriptions')" :section="{ label: t('nav.subscriptions'), to: `/companies/${ctx.companyId.value}/subscriptions` }">
    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <UEmpty v-else-if="empty" icon="i-lucide-package" :title="t('page.companySubscriptions.empty')" variant="naked" />
    <div v-else class="space-y-2">
      <USkeleton class="h-10 w-full" />
      <USkeleton v-for="i in 2" :key="i" class="h-32 w-full" />
    </div>
  </CompanyPage>
</template>
