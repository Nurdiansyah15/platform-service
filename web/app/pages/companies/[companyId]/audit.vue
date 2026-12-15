<script setup lang="ts">
const { t } = useI18n()
const ctx = useCompanyContext()
const perms = useCompanyPermissions()

const path = computed(() =>
  ctx.canAccess.value && perms.can('audit.read') ? `/api/v1/companies/${ctx.companyId.value}/audit-logs` : null)
</script>

<template>
  <CompanyPage :title="t('nav.audit')" :section="{ label: t('nav.audit'), to: `/companies/${ctx.companyId.value}/audit` }">
    <AuditLogList v-if="path" :path="path" />
    <UEmpty v-else-if="perms.loaded.value" icon="i-lucide-lock" :title="t('page.companyAudit.noAccess.title')" :description="t('page.companyAudit.noAccess.description')" variant="naked" />
  </CompanyPage>
</template>
