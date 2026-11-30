<script setup lang="ts">
definePageMeta({ middleware: 'admin' })
</script>

<template>
  <AppPage title="Audit" description="Jejak audit seluruh platform, termasuk login gagal.">
    <AuditLogList path="/api/v1/admin/audit-logs" admin />
  </AppPage>
</template>
