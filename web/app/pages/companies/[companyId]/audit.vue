<script setup lang="ts">
const ctx = useCompanyContext()
const perms = useCompanyPermissions()

const path = computed(() =>
  ctx.canAccess.value && perms.can('audit.read') ? `/api/v1/companies/${ctx.companyId.value}/audit-logs` : null)
</script>

<template>
  <CompanyPage title="Audit" :section="{ label: 'Audit', to: `/companies/${ctx.companyId.value}/audit` }">
    <AuditLogList v-if="path" :path="path" />
    <UEmpty v-else-if="perms.loaded.value" icon="i-lucide-lock" title="Tidak punya akses" description="Butuh permission Lihat audit." variant="naked" />
  </CompanyPage>
</template>
