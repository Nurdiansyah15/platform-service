<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { TableColumn } from '@nuxt/ui'
import type { PermissionGroupResponse, PermissionResponse, ScopeTypeResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const api = useApi()
const ctx = useSolutionContext()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()
const { t } = useI18n()
const status = ref<string | undefined>(undefined)
const group = ref<string | undefined>(undefined)
const source = ref<string | undefined>(undefined)
const list = useListQuery<PermissionResponse>(
  () => `/api/v1/solutions/${ctx.solutionId.value}/permissions`,
  { filters: { status, group, source }, limit: 50, syncUrl: true },
)

const sourceOptions = computed(() => [
  { label: t('page.adminSolutionPermissions.source.all'), value: undefined as string | undefined },
  { label: t('page.adminSolutionPermissions.source.sync'), value: 'sync' as string | undefined },
  { label: t('page.adminSolutionPermissions.source.manual'), value: 'manual' as string | undefined },
])

// ── Permission manual: tambah / ubah / deprecate ──
const showForm = ref(false)
const editing = ref<PermissionResponse | null>(null)
function openCreate() {
  editing.value = null
  showForm.value = true
}
function openEdit(p: PermissionResponse) {
  editing.value = p
  showForm.value = true
}
function onSaved(p: PermissionResponse) {
  toast.add({ title: editing.value ? t('page.adminSolutionPermissions.permission.updated') : t('page.adminSolutionPermissions.permission.added', { code: p.code }), color: 'success' })
  list.reload()
}
async function setStatus(p: PermissionResponse, next: 'active' | 'deprecated') {
  if (next === 'deprecated') {
    const ok = await confirm({
      title: t('page.adminSolutionPermissions.permission.confirmTitle', { name: p.name }),
      description: t('page.adminSolutionPermissions.permission.confirmDescription'),
      confirmLabel: t('common.delete'),
      danger: true,
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/permissions/${p.id}`, { status: next })
    toast.add({ title: next === 'active' ? t('page.adminSolutionPermissions.permission.activated') : t('page.adminSolutionPermissions.permission.deprecated'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}
// ── Scope type manual: tambah / ubah / deprecate ──
const showScopeForm = ref(false)
const editingScope = ref<ScopeTypeResponse | null>(null)
function openScopeForm(st: ScopeTypeResponse | null) {
  editingScope.value = st
  showScopeForm.value = true
}
function onScopeSaved(st: ScopeTypeResponse) {
  toast.add({ title: editingScope.value ? t('page.adminSolutionPermissions.scope.updated') : t('page.adminSolutionPermissions.scope.added', { name: st.name }), color: 'success' })
  scopeTypes.load(true)
}
async function setScopeStatus(st: ScopeTypeResponse, next: 'active' | 'deprecated') {
  if (next === 'deprecated') {
    const ok = await confirm({
      title: t('page.adminSolutionPermissions.scope.confirmTitle', { name: st.name }),
      description: t('page.adminSolutionPermissions.scope.confirmDescription'),
      confirmLabel: t('common.delete'),
      danger: true,
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/scope-types/${st.id}`, { status: next })
    toast.add({ title: next === 'active' ? t('page.adminSolutionPermissions.scope.activated') : t('page.adminSolutionPermissions.scope.deprecated'), color: 'success' })
    scopeTypes.load(true)
  } catch (err) {
    toastError(err)
  }
}
function scopeActions(st: ScopeTypeResponse) {
  return [[
    { label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openScopeForm(st) },
    st.status === 'active'
      ? { label: t('common.delete'), icon: 'i-lucide-trash-2', color: 'error' as const, onSelect: () => setScopeStatus(st, 'deprecated') }
      : { label: t('page.adminSolutionPermissions.activate'), icon: 'i-lucide-rotate-ccw', onSelect: () => setScopeStatus(st, 'active') },
  ]]
}

// ── Grup manual: tambah / ubah / deprecate ──
const showGroupForm = ref(false)
const editingGroup = ref<PermissionGroupResponse | null>(null)
function openGroupForm(g: PermissionGroupResponse | null) {
  editingGroup.value = g
  showGroupForm.value = true
}
function onGroupSaved(g: PermissionGroupResponse) {
  toast.add({ title: editingGroup.value ? t('page.adminSolutionPermissions.group.updated') : t('page.adminSolutionPermissions.group.added', { name: g.name }), color: 'success' })
  loadGroups()
  list.reload()
}
async function setGroupStatus(g: PermissionGroupResponse, next: 'active' | 'deprecated') {
  if (next === 'deprecated') {
    const ok = await confirm({
      title: t('page.adminSolutionPermissions.group.confirmTitle', { name: g.name }),
      description: t('page.adminSolutionPermissions.group.confirmDescription'),
      confirmLabel: t('common.delete'),
      danger: true,
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/permission-groups/${g.id}`, { status: next })
    toast.add({ title: next === 'active' ? t('page.adminSolutionPermissions.group.activated') : t('page.adminSolutionPermissions.group.deprecated'), color: 'success' })
    loadGroups()
  } catch (err) {
    toastError(err)
  }
}
function groupActions(g: PermissionGroupResponse) {
  return [[
    { label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openGroupForm(g) },
    g.status === 'active'
      ? { label: t('common.delete'), icon: 'i-lucide-trash-2', color: 'error' as const, onSelect: () => setGroupStatus(g, 'deprecated') }
      : { label: t('page.adminSolutionPermissions.activate'), icon: 'i-lucide-rotate-ccw', onSelect: () => setGroupStatus(g, 'active') },
  ]]
}

function rowActions(p: PermissionResponse) {
  return [[
    { label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openEdit(p) },
    p.status === 'active'
      ? { label: t('common.delete'), icon: 'i-lucide-trash-2', color: 'error' as const, onSelect: () => setStatus(p, 'deprecated') }
      : { label: t('page.adminSolutionPermissions.activate'), icon: 'i-lucide-rotate-ccw', onSelect: () => setStatus(p, 'active') },
  ]]
}

const scopeTypes = useScopeTypes(() => ctx.solutionId.value)
const groups = ref<PermissionGroupResponse[]>([])
async function loadGroups() {
  try {
    groups.value = (await api.get<PermissionGroupResponse[]>(`/api/v1/solutions/${ctx.solutionId.value}/permission-groups`)).data
  } catch {
    groups.value = []
  }
}
watch(() => ctx.solutionId.value, loadGroups, { immediate: true })
const orderedGroups = computed(() => orderGroupTree(groups.value))

const groupOptions = computed(() => [
  { label: t('page.adminSolutionPermissions.group.all'), value: undefined as string | undefined },
  ...orderedGroups.value.map(({ group: g, path }) => ({ label: path, value: g.code as string | undefined })),
  { label: t('page.adminSolutionPermissions.group.none'), value: '-' as string | undefined },
])
const customScopes = computed(() => scopeTypes.items.value.filter(s => !s.builtin))

const StatusBadge = resolveComponent('StatusBadge')
const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const columns = computed<TableColumn<PermissionResponse>[]>(() => [
  {
    accessorKey: 'name',
    header: t('page.adminSolutionPermissions.columns.permission'),
    cell: ({ row }) => h('div', [
      h('p', { class: 'text-highlighted' }, row.original.name),
      h('p', { class: 'font-mono text-xs text-muted' }, row.original.code),
      row.original.description ? h('p', { class: 'text-xs text-muted' }, row.original.description) : null,
    ]),
  },
  {
    id: 'group',
    header: t('page.adminSolutionPermissions.columns.group'),
    cell: ({ row }) => row.original.group
      ? h('span', { class: 'text-highlighted' }, row.original.group.name)
      : h('span', { class: 'text-muted' }, '—'),
  },
  {
    id: 'allowed_scopes',
    header: t('page.adminSolutionPermissions.columns.allowedScopes'),
    cell: ({ row }) => row.original.allowed_scopes.length
      ? h('span', row.original.allowed_scopes.map(s => scopeTypes.nameOf(s)).join(', '))
      : h('span', { class: 'text-muted' }, t('page.adminSolutionPermissions.columns.allLevels')),
  },
  {
    accessorKey: 'source',
    header: t('page.adminSolutionPermissions.columns.source'),
    cell: ({ row }) => h(UBadge, row.original.source === 'manual'
      ? { label: t('page.adminSolutionPermissions.badge.manual'), color: 'primary', variant: 'subtle', size: 'sm' }
      : { label: t('page.adminSolutionPermissions.badge.sync'), color: 'neutral', variant: 'subtle', size: 'sm' }),
  },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    header: '',
    cell: ({ row }) => row.original.source === 'manual'
      ? h('div', { class: 'flex justify-end' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
          () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', size: 'sm', 'aria-label': t('common.actions') })))
      : null,
  },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionPermissions.title')" :trail="[{ label: t('page.adminSolutionPermissions.title') }]">
    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-refresh-cw"
      :title="t('page.adminSolutionPermissions.alert.title')"
      :description="t('page.adminSolutionPermissions.alert.description')"
    />

    <div class="grid gap-4 lg:grid-cols-2">
      <SectionCard :title="t('page.adminSolutionPermissions.scope.cardTitle')" :description="t('page.adminSolutionPermissions.scope.cardDescription')">
        <template #actions>
          <UButton icon="i-lucide-plus" size="sm" variant="soft" @click="openScopeForm(null)">{{ t('page.adminSolutionPermissions.scope.add') }}</UButton>
        </template>
        <ul class="divide-y divide-default text-sm">
          <li v-for="s in scopeTypes.items.value" :key="s.code" class="flex items-start justify-between gap-3 py-2">
            <div class="min-w-0">
              <p class="text-highlighted">{{ scopeTypes.nameOf(s.code) }} <span class="font-mono text-xs text-muted">{{ s.code }}</span></p>
              <p class="text-xs text-muted">
                {{ s.builtin ? t('page.adminSolutionPermissions.scope.builtin') : s.parent === 'branch' ? t('page.adminSolutionPermissions.scope.underBranch') : t('page.adminSolutionPermissions.scope.underCompany') }}
                <template v-if="s.description"> · {{ s.description }}</template>
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <UBadge v-if="!s.builtin" :label="s.source === 'manual' ? t('page.adminSolutionPermissions.badge.manual') : t('page.adminSolutionPermissions.badge.sync')" :color="s.source === 'manual' ? 'primary' : 'neutral'" variant="subtle" size="sm" />
              <StatusBadge v-if="s.status !== 'active'" :status="s.status" size="xs" />
              <UDropdownMenu v-if="s.source === 'manual'" :items="scopeActions(s)" :content="{ align: 'end' }">
                <UButton icon="i-lucide-ellipsis-vertical" color="neutral" variant="ghost" size="xs" :aria-label="t('page.adminSolutionPermissions.scope.actionsLabel')" />
              </UDropdownMenu>
            </div>
          </li>
        </ul>
        <p v-if="!customScopes.length" class="text-xs text-muted">{{ t('page.adminSolutionPermissions.scope.noCustom') }}</p>
      </SectionCard>

      <SectionCard :title="t('page.adminSolutionPermissions.group.cardTitle')" :description="t('page.adminSolutionPermissions.group.cardDescription')">
        <template #actions>
          <UButton icon="i-lucide-plus" size="sm" variant="soft" @click="openGroupForm(null)">{{ t('page.adminSolutionPermissions.group.add') }}</UButton>
        </template>
        <ul v-if="groups.length" class="divide-y divide-default text-sm">
          <li v-for="{ group: g, depth } in orderedGroups" :key="g.code" class="flex items-start justify-between gap-3 py-2">
            <div class="flex min-w-0 items-start gap-1.5" :style="{ paddingLeft: `${depth * 1.25}rem` }">
              <UIcon v-if="depth" name="i-lucide-corner-down-right" class="mt-0.5 size-3.5 shrink-0 text-dimmed" />
              <div class="min-w-0">
                <p class="text-highlighted">{{ g.name }} <span class="font-mono text-xs text-muted">{{ g.code }}</span></p>
                <p v-if="g.description" class="text-xs text-muted">{{ g.description }}</p>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <UBadge :label="g.source === 'manual' ? t('page.adminSolutionPermissions.badge.manual') : t('page.adminSolutionPermissions.badge.sync')" :color="g.source === 'manual' ? 'primary' : 'neutral'" variant="subtle" size="sm" />
              <StatusBadge v-if="g.status !== 'active'" :status="g.status" size="xs" />
              <UDropdownMenu v-if="g.source === 'manual'" :items="groupActions(g)" :content="{ align: 'end' }">
                <UButton icon="i-lucide-ellipsis-vertical" color="neutral" variant="ghost" size="xs" :aria-label="t('page.adminSolutionPermissions.group.actionsLabel')" />
              </UDropdownMenu>
            </div>
          </li>
        </ul>
        <p v-else class="text-xs text-muted">{{ t('page.adminSolutionPermissions.group.empty') }}</p>
      </SectionCard>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" :placeholder="t('page.adminSolutionPermissions.searchPlaceholder')" class="w-full sm:w-72" />
      <USelect v-model="group" :items="groupOptions" :placeholder="t('page.adminSolutionPermissions.group.all')" class="w-44" />
      <USelect v-model="source" :items="sourceOptions" :placeholder="t('page.adminSolutionPermissions.source.all')" class="w-40" />
      <USelect v-model="status" :items="statusOptions(['active', 'deprecated'])" :placeholder="t('status.all')" class="w-40" />
      <UButton icon="i-lucide-plus" class="ml-auto" @click="openCreate">{{ t('page.adminSolutionPermissions.add') }}</UButton>
    </div>

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-key-round" :title="t('page.adminSolutionPermissions.empty.title')" :description="t('page.adminSolutionPermissions.empty.description')" variant="naked" />
      </template>
    </UTable>

    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <PermissionFormModal
      v-model:open="showForm"
      :solution-id="ctx.solutionId.value"
      :permission="editing"
      :groups="groups"
      :scope-types="scopeTypes.items.value"
      @saved="onSaved"
    />
    <ScopeTypeFormModal
      v-model:open="showScopeForm"
      :solution-id="ctx.solutionId.value"
      :scope-type="editingScope"
      @saved="onScopeSaved"
    />
    <PermissionGroupFormModal
      v-model:open="showGroupForm"
      :solution-id="ctx.solutionId.value"
      :group="editingGroup"
      :groups="groups"
      @saved="onGroupSaved"
    />
  </SolutionPage>
</template>
