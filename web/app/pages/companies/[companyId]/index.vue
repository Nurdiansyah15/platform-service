<script setup lang="ts">
import type { CompanySummary } from '~/types/api'

const { t } = useI18n()
const ctx = useCompanyContext()
const perms = useCompanyPermissions()
const api = useApi()
const summary = ref<CompanySummary | null>(null)

const base = computed(() => `/companies/${ctx.companyId.value}`)

watch([ctx.companyId, ctx.canAccess], async ([id, ok]) => {
  summary.value = null
  if (!id || !ok) return
  try {
    summary.value = (await api.get<CompanySummary>(`/api/v1/companies/${id}/summary`)).data
  } catch {
    // kartu tetap tampil sebagai skeleton; error utama ditangani CompanyPage
  }
}, { immediate: true })

const actions = computed(() => [
  { title: t('page.companyOverview.actions.addMember.title'), description: t('page.companyOverview.actions.addMember.description'), icon: 'i-lucide-user-plus', to: `${base.value}/members?add=1`, show: perms.can('member.manage') },
  { title: t('page.companyOverview.actions.manageRoles.title'), description: t('page.companyOverview.actions.manageRoles.description'), icon: 'i-lucide-shield-plus', to: `${base.value}/roles`, show: perms.can('role.manage') },
  { title: t('page.companyOverview.actions.addBranch.title'), description: t('page.companyOverview.actions.addBranch.description'), icon: 'i-lucide-git-branch-plus', to: `${base.value}/branches?add=1`, show: perms.can('branch.manage') },
].filter(a => a.show).map(({ show: _show, ...a }) => a))
</script>

<template>
  <CompanyPage :title="ctx.company.value?.name ?? t('nav.overview')">
    <template #title-trailing>
      <StatusBadge v-if="ctx.company.value" :status="ctx.company.value.status" />
    </template>
    <template #description>
      <p class="text-sm text-muted">{{ ctx.company.value?.slug }}</p>
    </template>

    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard :label="t('page.companyOverview.stats.activeMembers')" icon="i-lucide-users" :value="summary?.members.active" :to="`${base}/members`"
        :hint="summary && summary.members.invited ? t('page.companyOverview.stats.invitedHint', { n: summary.members.invited }, summary.members.invited) : undefined" />
      <StatCard :label="t('nav.branches')" icon="i-lucide-git-branch" :value="summary?.branches" :to="`${base}/branches`" />
      <StatCard :label="t('page.companyOverview.stats.customRoles')" icon="i-lucide-shield" :value="summary?.custom_roles" :to="`${base}/roles`" />
      <StatCard :label="t('page.companyOverview.stats.roleAssignments')" icon="i-lucide-badge-check" :value="summary?.role_assignments" :hint="t('page.companyOverview.stats.roleAssignmentsHint')" />
    </div>

    <div v-if="actions.length">
      <h2 class="mb-3 text-sm font-semibold text-highlighted">{{ t('page.companyOverview.getStarted') }}</h2>
      <div class="grid gap-4 sm:grid-cols-3">
        <UPageCard v-for="a in actions" :key="a.to" v-bind="a" variant="outline" spotlight />
      </div>
    </div>
  </CompanyPage>
</template>
