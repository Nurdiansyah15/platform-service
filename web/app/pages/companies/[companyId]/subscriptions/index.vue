<script setup lang="ts">
import type { SolutionResponse, SubscriptionResponse } from '~/types/api'

const { t } = useI18n()
const ctx = useCompanyContext()
const auth = useAuthStore()
const api = useApi()
const fetchAll = useFetchAll()

const solutions = ref<SolutionResponse[]>([])
const subs = ref<SubscriptionResponse[]>([])
const loading = ref(false)
const error = ref('')

watch([ctx.companyId, ctx.canAccess], async () => {
  if (!ctx.canAccess.value) return
  loading.value = true
  error.value = ''
  try {
    const [s, list] = await Promise.all([
      fetchAll<SolutionResponse>('/api/v1/solutions', { status: 'active' }),
      api.get<SubscriptionResponse[]>(`/api/v1/companies/${ctx.companyId.value}/subscriptions`, { query: { limit: 100 } }),
    ])
    solutions.value = s.filter(x => x.id !== auth.solution?.id)
    subs.value = list.data
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.companySubscriptions.loadFailed')
  } finally {
    loading.value = false
  }
}, { immediate: true })

const LIVE = ['trialing', 'active', 'past_due']
const liveOf = (id: string) => subs.value.find(s => s.solution_id === id && LIVE.includes(s.status))
// Yang dilanggan lebih dulu.
const rows = computed(() => solutions.value
  .map(s => ({ solution: s, sub: liveOf(s.id) }))
  .sort((a, b) => Number(!!b.sub) - Number(!!a.sub)))

function summary(s: SubscriptionResponse) {
  if (s.status === 'trialing') return t('page.companySubscriptions.summary.trialUntil', { date: formatDate(s.trial_ends_at) })
  if (s.cancel_at_period_end) return t('page.companySubscriptions.summary.stops', { date: formatDate(s.current_period_end) })
  if (s.status === 'past_due') return t('page.companySubscriptions.summary.ended', { date: formatDate(s.current_period_end) })
  return t(s.auto_renew ? 'page.companySubscriptions.summary.renews' : 'page.companySubscriptions.summary.until', { date: formatDate(s.current_period_end) })
}
</script>

<template>
  <CompanyPage :title="t('nav.subscriptions')" :section="{ label: t('nav.subscriptions'), to: `/companies/${ctx.companyId.value}/subscriptions` }">
    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <div v-else-if="loading && !rows.length" class="space-y-2">
      <USkeleton v-for="i in 3" :key="i" class="h-16 w-full" />
    </div>
    <UEmpty v-else-if="!rows.length" icon="i-lucide-package" :title="t('page.companySubscriptions.empty')" variant="naked" />
    <ul v-else class="divide-y divide-default rounded-lg border border-default">
      <li v-for="r in rows" :key="r.solution.id">
        <NuxtLink
          :to="`/companies/${ctx.companyId.value}/subscriptions/${r.solution.id}`"
          class="flex items-center gap-3 px-4 py-3 hover:bg-elevated/50"
        >
          <div class="min-w-0 flex-1">
            <p class="truncate font-medium text-highlighted">{{ r.solution.name }}</p>
            <p class="truncate text-sm text-muted">{{ r.sub ? `${r.sub.plan_name} · ${summary(r.sub)}` : t('page.companySubscriptions.notSubscribed') }}</p>
          </div>
          <StatusBadge v-if="r.sub" :status="r.sub.status" />
          <UIcon name="i-lucide-chevron-right" class="size-4 shrink-0 text-dimmed" />
        </NuxtLink>
      </li>
    </ul>
  </CompanyPage>
</template>
