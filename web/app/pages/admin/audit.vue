<script setup lang="ts">
definePageMeta({ middleware: 'admin' })

const { t } = useI18n()
</script>

<template>
  <AppPage :title="t('nav.audit')" :description="t('page.adminAudit.description')">
    <AuditLogList path="/api/v1/admin/audit-logs" admin />
  </AppPage>
</template>
