<script setup lang="ts">
// Menu apps (grid) di navbar: pintasan ke solution lain untuk company aktif.
const { t } = useI18n()
const auth = useAuthStore()
const { apps, launchHref } = useApps()
</script>

<template>
  <UPopover v-if="apps.length" :content="{ align: 'end' }">
    <UButton icon="i-lucide-layout-grid" color="neutral" variant="soft" :aria-label="t('appsMenu.title')" />

    <template #content>
      <div class="w-80 p-3">
        <p class="mb-2 px-1 text-xs font-medium text-muted">{{ t('appsMenu.title') }}</p>
        <div class="grid grid-cols-3 gap-1">
          <component
            :is="app.is_current ? 'div' : 'a'"
            v-for="app in apps"
            :key="app.id"
            :href="app.is_current ? undefined : app.subscription_required ? `/companies/${auth.activeCompanyId}/subscriptions/${app.id}` : launchHref(app)"
            class="flex flex-col items-center gap-1.5 rounded-lg p-2 text-center transition"
            :class="app.is_current ? 'bg-nav-active' : 'hover:bg-elevated'"
            :title="app.description ?? app.name"
          >
            <AppIcon :app="app" size="md" />
            <span class="line-clamp-2 text-xs text-highlighted">{{ app.name }}</span>
            <span v-if="app.subscription_required" class="text-xs text-warning">{{ t('appsMenu.notSubscribed') }}</span>
          </component>
        </div>
      </div>
    </template>
  </UPopover>
</template>
