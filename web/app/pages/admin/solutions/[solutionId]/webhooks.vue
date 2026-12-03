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
    toastError(err, 'Gagal memuat jenis event')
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
  if (!/^https?:\/\/\S+$/.test(s.url.trim())) errors.push({ name: 'url', message: 'URL tidak valid' })
  if (!s.event_types.length) errors.push({ name: 'event_types', message: 'Pilih minimal satu event' })
  return errors
}

function revealSecret(w: WebhookWithSecretResponse, title: string) {
  secretModal.open({ title, clientId: w.id, secret: w.secret, idLabel: 'ID webhook', secretLabel: 'Secret HMAC' })
}

async function onSubmit(e: FormSubmitEvent<typeof state>) {
  saving.value = true
  try {
    const body = { url: e.data.url.trim(), event_types: e.data.event_types }
    if (editing.value) {
      await api.patch(`/api/v1/webhooks/${editing.value.id}`, body)
      toast.add({ title: 'Webhook diperbarui', color: 'success' })
    } else {
      const res = await api.post<WebhookWithSecretResponse>(`/api/v1/solutions/${ctx.solutionId.value}/webhooks`, body)
      revealSecret(res.data, 'Webhook dibuat')
    }
    showForm.value = false
    list.reload()
  } catch (err) {
    const fields = fieldErrors(err)
    if (fields.length) formRef.value?.setErrors(fields)
    else toastError(err, 'Gagal menyimpan webhook')
  } finally {
    saving.value = false
  }
}

async function setStatus(w: WebhookResponse, next: 'active' | 'disabled') {
  if (next === 'disabled') {
    const ok = await confirm({
      title: 'Matikan webhook?',
      description: 'Pengiriman berhenti. Event yang terjadi selama dimatikan tidak dikirim setelah diaktifkan lagi.',
      confirmLabel: 'Matikan',
    })
    if (!ok) return
  }
  try {
    await api.patch(`/api/v1/webhooks/${w.id}`, { status: next })
    toast.add({ title: next === 'active' ? 'Webhook diaktifkan' : 'Webhook dimatikan', color: 'success' })
    list.reload()
  } catch (err) {
    toastError(err)
  }
}

async function rotate(w: WebhookResponse) {
  const ok = await confirm({
    title: 'Ganti secret webhook?',
    description: 'Secret lama langsung tidak dipakai. Pengiriman yang ditolak penerima selama pergantian dicoba ulang otomatis.',
    confirmLabel: 'Ganti secret',
  })
  if (!ok) return
  try {
    revealSecret((await api.post<WebhookWithSecretResponse>(`/api/v1/webhooks/${w.id}/rotate-secret`)).data, 'Secret baru')
  } catch (err) {
    toastError(err)
  }
}

async function test(w: WebhookResponse) {
  try {
    const r = (await api.post<WebhookTestResponse>(`/api/v1/webhooks/${w.id}/test`)).data
    toast.add(r.success
      ? { title: 'Uji berhasil', description: `HTTP ${r.status_code} dalam ${r.duration_ms} ms`, color: 'success' }
      : { title: 'Uji gagal', description: r.status_code ? `HTTP ${r.status_code}` : r.error ?? '', color: 'error' })
  } catch (err) {
    toastError(err, 'Gagal mengirim uji')
  }
}

async function remove(w: WebhookResponse) {
  const ok = await confirm({
    title: 'Hapus webhook?',
    description: 'Pengiriman yang tersisa tidak dikirim lagi. Tindakan ini permanen.',
    confirmLabel: 'Hapus',
    danger: true,
    typeToConfirm: hostOf(w.url),
  })
  if (!ok) return
  try {
    await api.del(`/api/v1/webhooks/${w.id}`)
    toast.add({ title: 'Webhook dihapus', color: 'success' })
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
      { label: 'Riwayat pengiriman', icon: 'i-lucide-history', onSelect: () => { deliveriesOf.value = w } },
      { label: 'Kirim uji', icon: 'i-lucide-send', onSelect: () => test(w) },
    ],
    [
      { label: 'Ubah', icon: 'i-lucide-pencil', onSelect: () => openForm(w) },
      { label: 'Ganti secret', icon: 'i-lucide-rotate-cw', onSelect: () => rotate(w) },
      w.status === 'active'
        ? { label: 'Matikan', icon: 'i-lucide-pause', onSelect: () => setStatus(w, 'disabled') }
        : { label: 'Aktifkan', icon: 'i-lucide-play', onSelect: () => setStatus(w, 'active') },
    ],
    [{ label: 'Hapus', icon: 'i-lucide-trash-2', color: 'error', onSelect: () => remove(w) }],
  ]
}

const UBadge = resolveComponent('UBadge')
const UButton = resolveComponent('UButton')
const UDropdownMenu = resolveComponent('UDropdownMenu')
const StatusBadge = resolveComponent('StatusBadge')

const columns: TableColumn<WebhookResponse>[] = [
  { accessorKey: 'url', header: 'URL', cell: ({ row }) => h('p', { class: 'max-w-sm truncate font-medium text-highlighted', title: row.original.url }, row.original.url) },
  {
    accessorKey: 'event_types',
    header: 'Event',
    cell: ({ row }) => h('div', { class: 'flex max-w-md flex-wrap gap-1' },
      row.original.event_types.map(e => h(UBadge, { size: 'xs', color: 'neutral', variant: 'outline' }, () => e))),
  },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => h(StatusBadge, { status: row.original.status }) },
  {
    id: 'actions',
    cell: ({ row }) => h('div', { class: 'text-right' }, h(UDropdownMenu, { items: rowActions(row.original), content: { align: 'end' } },
      () => h(UButton, { icon: 'i-lucide-ellipsis-vertical', color: 'neutral', variant: 'ghost', 'aria-label': 'Aksi' }))),
  },
]
</script>

<template>
  <SolutionPage title="Webhook" :trail="[{ label: 'Webhook' }]">
    <template #actions>
      <UButton icon="i-lucide-plus" @click="openForm(null)">Buat webhook</UButton>
    </template>

    <UAlert
      color="neutral"
      variant="subtle"
      icon="i-lucide-info"
      description="Event company dan user hanya dikirim untuk company yang punya subscription ke solution ini. Event yang terlewat dapat diambil backend solution lewat GET /events."
    />

    <USelect v-model="status" :items="statusOptions(['active', 'disabled'])" placeholder="Semua status" class="w-40" />
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />

    <UTable :data="list.items.value" :columns="columns" :loading="list.loading.value" class="rounded-lg border border-default">
      <template #empty>
        <UEmpty icon="i-lucide-webhook" title="Belum ada webhook" variant="naked" />
      </template>
    </UTable>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="showForm" :title="editing ? 'Ubah webhook' : 'Buat webhook'">
      <template #body>
        <UForm ref="formRef" :state="state" :validate="validate" class="space-y-4" @submit="onSubmit">
          <UFormField label="URL" name="url" required>
            <UInput v-model="state.url" placeholder="https://kasir.contoh.com/hooks/platform" class="w-full" autofocus />
          </UFormField>
          <UFormField label="Event" name="event_types" required :help="editing ? 'Event yang baru dipilih hanya dikirim sejak sekarang.' : undefined">
            <USelectMenu v-model="state.event_types" :items="eventItems" value-key="value" multiple placeholder="Pilih event" class="w-full" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="showForm = false">Batal</UButton>
            <UButton type="submit" :loading="saving">{{ editing ? 'Simpan' : 'Buat webhook' }}</UButton>
          </div>
        </UForm>
      </template>
    </UModal>

    <WebhookDeliveries v-model:webhook="deliveriesOf" />
  </SolutionPage>
</template>
