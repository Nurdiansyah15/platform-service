<script setup lang="ts">
import type { RoleResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const { t } = useI18n()
const route = useRoute()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const roleId = computed(() => String(route.params.roleId))
const base = computed(() => `/admin/solutions/${ctx.solutionId.value}/roles`)
const role = ref<RoleResponse | null>(null)
const error = ref('')
const showEdit = ref(false)

async function load() {
  error.value = ''
  try {
    role.value = (await api.get<RoleResponse>(`/api/v1/roles/${roleId.value}`)).data
  } catch (err) {
    error.value = (err as { message?: string }).message || t('page.adminSolutionRole.loadFailed')
  }
}
watch(roleId, load, { immediate: true })

async function remove() {
  if (!role.value) return
  const ok = await confirm({
    title: t('page.adminSolutionRole.confirm.delete.title', { name: role.value.name }),
    description: t('page.adminSolutionRole.confirm.delete.description', { n: role.value.member_count }, role.value.member_count),
    confirmLabel: t('page.adminSolutionRole.actions.delete'),
    danger: true,
    typeToConfirm: role.value.code,
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/roles/${role.value.id}`)
    toast.add({ title: t('page.adminSolutionRole.toast.deleted'), color: 'success' })
    await navigateTo(base.value)
  } catch (err) {
    toastError(err)
  }
}
</script>

<template>
  <SolutionPage
    :title="role?.name ?? t('nav.roles')"
    :trail="[{ label: t('page.adminSolutionRoles.title'), to: base }, ...(role ? [{ label: role.name }] : [])]"
  >
    <template #title-trailing>
      <UBadge v-if="role?.is_system" variant="subtle" color="warning">{{ t('page.adminSolutionRole.systemReadOnly') }}</UBadge>
    </template>
    <template #description>
      <div v-if="role" class="space-y-1">
        <p class="font-mono text-xs text-muted">{{ role.code }} · {{ t('page.adminSolutionRole.holdersAllCompanies', { n: role.member_count }, role.member_count) }}</p>
        <p v-if="role.description" class="text-sm text-muted">{{ role.description }}</p>
      </div>
    </template>
    <template #actions>
      <template v-if="role && !role.is_system">
        <UButton icon="i-lucide-pencil" color="neutral" variant="outline" @click="showEdit = true">{{ t('common.edit') }}</UButton>
        <UButton icon="i-lucide-trash-2" color="error" variant="ghost" :aria-label="t('page.adminSolutionRole.actions.delete')" @click="remove" />
      </template>
    </template>

    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <template v-else-if="role">
      <RolePermissionsEditor
        :role="role"
        :save-path="role.is_system ? undefined : `/api/v1/roles/${role.id}/permissions`"
        @saved="(n: number) => role && (role.permission_count = n)"
      />
    </template>
    <USkeleton v-else class="h-48 w-full" />

    <RoleFormModal
      v-if="role"
      v-model:open="showEdit"
      :role="role"
      create-path=""
      :update-path="(id: string) => `/api/v1/roles/${id}`"
      @saved="(r: RoleResponse) => { role = r; toast.add({ title: t('page.adminSolutionRole.toast.updated'), color: 'success' }) }"
    />
  </SolutionPage>
</template>
