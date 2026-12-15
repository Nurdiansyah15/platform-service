<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { UserResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const { t } = useI18n()
const route = useRoute()
const toast = useToast()

const status = ref<string | undefined>(undefined)
const isAdmin = ref<boolean | undefined>(undefined)

const list = useListQuery<UserResponse>('/api/v1/users', {
  filters: { status, is_platform_admin: isAdmin },
  syncUrl: true,
})
const showCreate = ref(route.query.create === '1')

const roleItems = computed(() => [
  { label: t('page.adminUsers.roles.all'), value: undefined },
  { label: t('page.adminUsers.roles.platformAdmin'), value: true },
  { label: t('page.adminUsers.roles.regular'), value: false },
])

const UAvatar = resolveComponent('UAvatar')
const UBadge = resolveComponent('UBadge')
const UIcon = resolveComponent('UIcon')
const StatusBadge = resolveComponent('StatusBadge')

const columns = computed<TableColumn<UserResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: t('page.adminUsers.columns.user'),
    cell: ({ row }) => h('div', { class: 'flex items-center gap-3' }, [
      h(UAvatar, { text: initials(row.original.name), size: 'sm' }),
      h('div', { class: 'min-w-0' }, [
        h('p', { class: 'truncate font-medium text-highlighted' }, row.original.name),
        h('p', { class: 'truncate text-xs text-muted' }, identifierOf(row.original)),
      ]),
    ]),
  },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'role',
    header: t('page.adminUsers.columns.role'),
    cell: ({ row }) => h('div', { class: 'flex flex-wrap gap-1' }, [
      row.original.is_platform_admin
        ? h(UBadge, { size: 'sm', variant: 'subtle', color: 'primary' }, () => t('page.adminUsers.roles.platformAdmin'))
        : h('span', { class: 'text-sm text-muted' }, t('page.adminUsers.roles.user')),
      !row.original.has_password ? h(UBadge, { size: 'sm', variant: 'subtle', color: 'warning' }, () => t('page.adminUsers.noPassword')) : null,
    ]),
  },
  { accessorKey: 'created_at', header: t('common.createdAt'), cell: ({ row }) => h('span', { class: 'text-muted' }, formatDate(row.original.created_at)) },
  { id: 'go', cell: () => h('div', { class: 'text-right' }, h(UIcon, { name: 'i-lucide-chevron-right', class: 'size-4 text-dimmed' })) },
])

function onCreated(u: UserResponse) {
  toast.add({ title: t('page.adminUsers.toast.created', { name: u.name }), description: t('page.adminUsers.toast.createdDescription'), color: 'success' })
  navigateTo(`/admin/users/${u.id}`)
}
</script>

<template>
  <AppPage :title="t('nav.users')" :description="t('page.adminUsers.description')">
    <template #actions>
      <UButton icon="i-lucide-user-plus" @click="showCreate = true">{{ t('page.adminUsers.create') }}</UButton>
    </template>

    <div class="flex flex-wrap items-center gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.adminUsers.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="status" :items="statusOptions(['active', 'inactive', 'suspended'])" :placeholder="t('status.all')" class="w-44" />
      <USelect v-model="isAdmin" :items="roleItems" :placeholder="t('page.adminUsers.roles.all')" class="w-44" />
    </div>

    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value"
      :actions="[{ label: t('common.retry'), color: 'neutral', variant: 'outline', onClick: list.reload }]" />

    <UTable
      :data="list.items.value"
      :columns="columns"
      :loading="list.loading.value"
      class="rounded-lg border border-default"
      :ui="{ tr: 'cursor-pointer' }"
      @select="(_e: Event, row: { original: UserResponse }) => navigateTo(`/admin/users/${row.original.id}`)"
    >
      <template #empty>
        <UEmpty icon="i-lucide-users" :title="t('page.adminUsers.empty.title')" :description="t('page.adminUsers.empty.description')" variant="naked" />
      </template>
    </UTable>

    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UserCreateModal v-model:open="showCreate" @created="onCreated" />
  </AppPage>
</template>
