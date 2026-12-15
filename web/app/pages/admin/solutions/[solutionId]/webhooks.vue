<script setup lang="ts">
import { h, resolveComponent } from 'vue'
import type { DropdownMenuItem, FormError, FormSubmitEvent, TableColumn } from '@nuxt/ui'
import type { EventTypeResponse, WebhookResponse, WebhookTestResponse, WebhookWithSecretResponse } from '~/types/api'
import SecretModal from '~/components/organisms/SecretModal.vue'

definePageMeta({ middleware: 'admin' })

const ctx = useSolutionContext()
const api = useApi()
const toast = useToast()
const overlay = useOverlay()
const secretModal = overlay.create(SecretModal)
const { toastError, fieldErrors } = useApiError()
const { confirm } = useConfirm()
const { t } = useI18n()
const formRef = useTemplateRef('formRef')

const status = ref<string | undefined>()
const list = useListQuery<WebhookResponse>(
  () => `/api/v1/solutions/${ctx.solutionId.value}/webhooks`,
  { filters: { status }, syncUrl: true },
)

const eventTypes = ref<EventTypeResponse[]>([])
onMounted(async () => {
  try {
    eventTypes.value = (await api.get<EventTypeResponse[]>('/api/v1/event-types')).data
  } catch (err) {
    toastError(err, t('page.adminSolutionWebhooks.toast.loadEventsFailed'))
  }
})
const eventItems = computed(() => eventTypes.value
  .filter(e => e.emitted || state.event_types.includes(e.type))
  .map(e => ({ label: e.type, value: e.type })))

const showForm = ref(false)
const editing = ref<WebhookResponse | null>(null)
const saving = ref(false)
const state = reactive<{ url: string; event_types: string[] }>({ url: '', event_types: [] })

function openForm(w: WebhookResponse | null) {
  editing.value = w
  Object.assign(state, { url: w?.url ?? '', event_types: [...(w?.event_types ?? [])] })
  showForm.value = true
}

function validate(s: typeof state): FormError[] {
  const errors: FormError[] = []
  if (!/^https?:\/\/\S+$/.test(s.url.trim())) errors.push({ name: 'url', message: t('page.adminSolutionWebhooks.validation.urlInvalid') })
  if (!s.event_types.length) errors.push({ name: 'event_types', message: t('page.adminSolutionWebhooks.validation.eventsRequired') })
  return errors
}

function revealSecret(w: WebhookWithSecretResponse, title: string) {
  secretModal.open({ title, clientId: w.id, secret: w.secret, idLabel: t('page.adminSolutionWebhooks.secret.idLabel'), secretLabel: t('page.adminSolutionWebhooks.secret.secretLabel') })
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const body = { url: e.data.url.trim(), event_types: e.data.event_types }
    if (editing.value) {
      await api.patch(`/api/v1/webhooks/${editing.value.id}`, body)
      toast.add({ title: t('page.adminSolutionWebhooks.toast.updated'), color: 'success' })
    } else {
      const res = await api.post<WebhookWithSecretResponse>(`/api/v1/solutions/${ctx.solutionId.value}/webhooks`, body)
      revealSecret(res.data, t('page.adminSolutionWebhooks.toast.created'))
    }
    showForm.value = false
    list.reload()
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, t('page.adminSolutionWebhooks.toast.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function setStatus(w: WebhookResponse, next: 'active' | 'disabled') {
  if (next === 'disabled') {
    const ok = await confirm({
      title: t('page.adminSolutionWebhooks.confirm.disableTitle'),
      description: t('page.adminSolutionWebhooks.confirm.disableDescription'),
      confirmLabel: t('page.adminSolutionWebhooks.actions.disable'),
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/webhooks/${w.id}`, { status: next })
    toast.add({ title: next === 'active' ? t('page.adminSolutionWebhooks.toast.activated') : t('page.adminSolutionWebhooks.toast.disabled'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

async function rotate(w: WebhookResponse) {
  const ok = await confirm({
    title: t('page.adminSolutionWebhooks.confirm.rotateTitle'),
    description: t('page.adminSolutionWebhooks.confirm.rotateDescription'),
    confirmLabel: t('page.adminSolutionWebhooks.actions.rotate'),
  })
  if (!ok) return
  try {
    revealSecret((await api.post<WebhookWithSecretResponse>(`/api/v1/webhooks/${w.id}/rotate-secret`)).data, t('page.adminSolutionWebhooks.toast.newSecret'))
  } catch (err) {
    toastError(err)
  }
}

async function test(w: WebhookResponse) {
  try {
    const r = (await api.post<WebhookTestResponse>(`/api/v1/webhooks/${w.id}/test`)).data
    toast.add(r.success
      ? { title: t('page.adminSolutionWebhooks.toast.testSuccess'), description: t('page.adminSolutionWebhooks.toast.testSuccessDescription', { code: r.status_code, ms: r.duration_ms }), color: 'success' }
      : { title: t('page.adminSolutionWebhooks.toast.testFailed'), description: r.status_code ? `HTTP ${r.status_code}` : r.error ?? '', color: 'error' })
  } catch (err) {
    toastError(err, t('page.adminSolutionWebhooks.toast.testSendFailed'))
  }
}

async function remove(w: WebhookResponse) {
  const ok = await confirm({
    title: t('page.adminSolutionWebhooks.confirm.removeTitle'),
    description: t('page.adminSolutionWebhooks.confirm.removeDescription'),
    confirmLabel: t('common.delete'),
    danger: true,
    typeToConfirm: hostOf(w.url),
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/webhooks/${w.id}`)
    toast.add({ title: t('page.adminSolutionWebhooks.toast.removed'), color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

function hostOf(url: string) {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}

const deliveriesOf = ref<WebhookResponse | null>(null)

function rowActions(w: WebhookResponse): DropdownMenuItem[][] {
  return [
    [
      { label: t('page.adminSolutionWebhooks.actions.deliveries'), icon: 'i-lucide-history', onSelect: () => { deliveriesOf.value = w } },
      { label: t('page.adminSolutionWebhooks.actions.sendTest'), icon: 'i-lucide-send', onSelect: () => test(w) },
    ],
    [
      { label: t('common.edit'), icon: 'i-lucide-pencil', onSelect: () => openForm(w) },
      { label: t('page.adminSolutionWebhooks.actions.rotate'), icon: 'i-lucide-rotate-cw', onSelect: () => rotate(w) },
      w.status === 'active'
        ? { label: t('page.adminSolutionWebhooks.actions.disable'), icon: 'i-lucide-pause', onSelect: () => setStatus(w, 'disabled') }
        : { label: t('page.adminSolutionWebhooks.actions.activate'), icon: 'i-lucide-play', onSelect: () => setStatus(w, 'active') },
    ],
    [{ label: t('common.delete'), icon: 'i-lucide-trash-2', color: 'error', onSelect: () => remove(w) }],
  ]
}

const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns = computed<TableColumn<WebhookResponse>[]>(() => [
  { accessorKey: 'url', header: 'URL', cell: ({ row }) => h('p', { class: 'max-w-sm truncate font-medium text-highlighted', title: row.original.url }, row.original.url) },
  {
    accessorKey: 'event_types',
    header: t('page.adminSolutionWebhooks.columns.event'),
    cell: ({ row }) => h('div', { class: 'flex max-w-md flex-wrap gap-1' },
      row.original.event_types.map(e => h(UBadge, { size: 'xs', color: 'neutral', variant: 'outline' }, () => e))),
  },
  { accessorKey: 'status', header: t('common.status'), cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': t('common.actions') }))),
  },
])
</script>

<template>
  <SolutionPage :title="t('page.adminSolutionWebhooks.title')" :trail="[{ label: t('page.adminSolutionWebhooks.title') }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">{{ t('page.adminSolutionWebhooks.create') }}</UButton>
    </template>

    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      :description="t('page.adminSolutionWebhooks.alert')"
    />

    <USelect v-model="status" :items="statusOptions(['active', 'disabled'])" :placeholder="t('status.all')" class="w-40" />
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-webhook" :title="t('page.adminSolutionWebhooks.empty')" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="showForm" :title="editing ? t('page.adminSolutionWebhooks.form.editTitle') : t('page.adminSolutionWebhooks.create')">
      <template #body>
        <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField label="URL" name="url" required>
            <UInput v-model="state.url" :placeholder="t('page.adminSolutionWebhooks.form.urlPlaceholder')" class="w-full" autofocus />
          </UFormField>
          <UFormField :label="t('page.adminSolutionWebhooks.form.eventsLabel')" name="event_types" required :help="editing ? t('page.adminSolutionWebhooks.form.eventsHelp') : undefined">
            <USelectMenu v-model="state.event_types" :items="eventItems" value-key="value" multiple :placeholder="t('page.adminSolutionWebhooks.form.eventsPlaceholder')" class="w-full" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="showForm = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="saving">{{ editing ? t('common.save') : t('page.adminSolutionWebhooks.create') }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>

    <WebhookDeliveries v-model:webhook="deliveriesOf" />
  </SolutionPage>
</template>
