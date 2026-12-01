<script setup lang="ts">
import type { PlanRequestResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const status = ref<string | undefined>('pending')
const list = useListQuery<PlanRequestResponse>('/api/v1/plan-requests', { filters: { status }, syncUrl: true })
const statusItems = [
  { label: 'Semua status', value: undefined as string | undefined },
  { label: 'Menunggu', value: 'pending' }, { label: 'Disetujui', value: 'approved' },
  { label: 'Ditolak', value: 'rejected' }, { label: 'Ditarik', value: 'canceled' },
]

const busy = ref('')

async function approve(r: PlanRequestResponse, force = false) {
  busy.value = r.id
  try {
    await api.post(`/api/v1/plan-requests/${r.id}/approve`, { force })
    toast.add({ title: 'Plan dipasang', color: 'success' })
  } catch (err) {
    const items = usageExceedsOf(err)
    if (!force && items.length) {
      const ok = await confirm({
        title: 'Pemakaian melebihi batas plan',
        description: `${usageExceedsText(items)}. Tetap pasang? Data tidak dihapus, hanya penambahan yang tertahan.`,
        confirmLabel: 'Tetap pasang',
        danger: true,
      })
      if (ok) await approve(r, true)
    } else {
      toastError(err, 'Gagal memasang plan')
    }
  } finally {
    busy.value = ''
    list.reload()
  }
}

const rejecting = ref<PlanRequestResponse | null>(null)
const rejectOpen = computed({ get: () => !!rejecting.value, set: (v) => { if (!v) rejecting.value = null } })
const reason = ref('')
async function reject() {
  if (!rejecting.value || !reason.value.trim()) return
  busy.value = rejecting.value.id
  try {
    await api.post(`/api/v1/plan-requests/${rejecting.value.id}/reject`, { reason: reason.value.trim() })
    toast.add({ title: 'Pengajuan ditolak', color: 'success' })
    rejecting.value = null
    list.reload()
  } catch (err) {
    toastError(err)
  } finally {
    busy.value = ''
  }
}
function openReject(r: PlanRequestResponse) {
  reason.value = ''
  rejecting.value = r
}
</script>

<template>
  <AppPage title="Pengajuan plan" description="Permintaan company atas plan yang tidak dapat dipilih sendiri.">
    <div class="flex flex-wrap gap-2">
      <UInput v-model="list.search.value" icon="i-lucide-search" placeholder="Cari company" class="w-full sm:w-72" />
      <USelect v-model="status" :items="statusItems" placeholder="Semua status" class="w-44" />
    </div>
    <UAlert v-if="list.error.value" color="error" variant="subtle" :title="list.error.value" />
    <UEmpty v-else-if="!list.loading.value && !list.items.value.length" icon="i-lucide-inbox" title="Tidak ada pengajuan" variant="naked" />
    <ul v-else class="divide-y divide-default rounded-lg border border-default">
      <li v-for="r in list.items.value" :key="r.id" class="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
        <div class="min-w-0 text-sm">
          <p class="font-medium text-highlighted">{{ r.company_name }} <StatusBadge :status="r.status === 'pending' ? 'waiting' : r.status" /></p>
          <p>{{ r.solution_name }} · {{ r.plan_name }} · {{ formatPrice(r.price, r.currency) }} {{ cycleLabel(r.months) }}</p>
          <p class="text-muted">Diajukan {{ r.requested_by_name }}, {{ formatDateTime(r.created_at) }}</p>
          <p v-if="r.note" class="mt-1 whitespace-pre-line">{{ r.note }}</p>
          <p v-if="r.decision_note" class="mt-1 text-muted">Keputusan: {{ r.decision_note }}</p>
        </div>
        <div class="flex shrink-0 gap-2">
          <UButton size="sm" color="neutral" variant="ghost" :to="`/companies/${r.company_id}/subscriptions/${r.solution_id}`">Lihat langganan</UButton>
          <template v-if="r.status === 'pending'">
            <UButton size="sm" color="neutral" variant="outline" :disabled="!!busy" @click="openReject(r)">Tolak</UButton>
            <UButton size="sm" :loading="busy === r.id" :disabled="!!busy" @click="approve(r)">Setujui</UButton>
          </template>
        </div>
      </li>
    </ul>
    <ListPagination v-model:page="list.page.value" :meta="list.meta.value" />

    <UModal v-model:open="rejectOpen" title="Tolak pengajuan" :description="rejecting ? `${rejecting.company_name} · ${rejecting.plan_name}` : ''">
      <template #body>
        <form class="space-y-4" @submit.prevent="reject">
          <UFormField label="Alasan" required help="Terlihat oleh company.">
            <UTextarea v-model="reason" :rows="3" maxlength="1000" class="w-full" autofocus />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="rejectOpen = false">Batal</UButton>
            <UButton type="submit" color="error" :disabled="!reason.trim()" :loading="!!busy">Tolak pengajuan</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </AppPage>
</template>
