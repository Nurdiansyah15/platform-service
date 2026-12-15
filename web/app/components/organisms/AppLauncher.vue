<script setup lang="ts">
// Launcher: kartu solution yang bisa dibuka untuk company aktif.
const { t } = useI18n()
const auth = useAuthStore()
const { apps, loading, launchHref } = useApps()
const others = computed(() => apps.value.filter(a => !a.is_current))
</script>

<template>
  <div v-if="loading || others.length">
    <h2 class="mb-3 text-sm font-semibold text-highlighted">{{ t('appLauncher.title') }}</h2>
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <template v-if="loading && !others.length">
        <USkeleton v-for="i in 3" :key="i" class="h-24 w-full rounded-lg" />
      </template>
      <AppCard
        v-for="app in others"
        :key="app.id"
        :app="app"
        :href="app.subscription_required ? `/companies/${auth.activeCompanyId}/subscriptions/${app.id}` : launchHref(app)"
        :badge="app.subscription_required ? t('appLauncher.notSubscribed') : undefined"
      />
    </div>
  </div>
</template>
