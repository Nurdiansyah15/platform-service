<script setup lang="ts">
import type { PlanResponse, SubscriptionResponse, UsageItemResponse } from '~/types/api'

definePageMeta({ middleware: 'admin' })

const route = useRoute()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const id = computed(() => String(route.params.subscriptionId ?? ''))
const base = computed(() => `/api/v1/subscriptions/${id.value}`)
const sub = ref<SubscriptionResponse | null>(null)
const usage = ref<UsageItemResponse[]>([])
const error = ref('')
const busy = ref(false)
const live = computed(() => !!sub.value && ['trialing', 'active', 'past_due'].includes(sub.value.status))

async function load() {
  error.value = ''
  try {
    const s = (await api.get<SubscriptionResponse>(base.value)).data
    sub.value = s
    usage.value = (await api.get<UsageItemResponse[]>(`/api/v1/companies/${s.company_id}/solutions/${s.solution_id}/usage`)).data
  } catch (err) {
    error.value = (err as { message?: string }).message || 'Gagal memuat langganan'
  }
}
watch(id, load, { immediate: true })

async function act(fn: () => Promise<unknown>, done: string) {
  busy.value = true
  try {
    await fn()
    toast.add({ title: done, color: 'success' })
    await load()
    return true
  } catch (err) {
    toastError(err)
    return false
  } finally {
    busy.value = false
  }
}

// ── Ganti plan ──
const planOpen = ref(false)
const plans = ref<PlanResponse[]>([])
const change = reactive({ plan_id: '', cycle: '', effective: 'auto' })
const cycles = computed(() => (plans.value.find(p => p.id === change.plan_id)?.cycles ?? []).filter(c => c.is_active))
watch(() => change.plan_id, () => { change.cycle = cycles.value[0]?.code ?? '' })
const effectiveItems = [
  { label: 'Otomatis', value: 'auto', description: 'Sekarang, kecuali ada hak yang berkurang.' },
  { label: 'Sekarang', value: 'now' }, { label: 'Akhir periode', value: 'period_end' },
]

async function openChange() {
  try {
    plans.value = await fetchAll<PlanResponse>(`/api/v1/solutions/${sub.value!.solution_id}/plans`, { is_active: true })
    Object.assign(change, { plan_id: '', cycle: '', effective: 'auto' })
    planOpen.value = true
  } catch (err) {
    toastError(err, 'Gagal memuat plan')
  }
}

async function submitChange(force = false) {
  busy.value = true
  try {
    await api.post(`${base.value}/change-plan`, {
      plan_id: change.plan_id, cycle: change.cycle, effective: change.effective === 'auto' ? undefined : change.effective, force,
    })
    planOpen.value = false
    toast.add({ title: 'Plan diganti', color: 'success' })
    await load()
  } catch (err) {
    const items = usageExceedsOf(err)
    if (!force && items.length) {
      const ok = await confirm({
        title: 'Pemakaian melebihi batas plan',
        description: `${usageExceedsText(items)}. Tetap ganti? Data tidak dihapus, hanya penambahan yang tertahan.`,
        confirmLabel: 'Tetap ganti',
        danger: true,
      })
      if (ok) await submitChange(true)
    } else {
      toastError(err, 'Gagal mengganti plan')
    }
  } finally {
    busy.value = false
  }
}

// ── Ketentuan ──
const terms = reactive({ auto_renew: true, end: '', custom_price: '', note: '' })
watch(sub, (s) => {
  if (s) Object.assign(terms, { auto_renew: s.auto_renew, end: '', custom_price: s.custom_price ?? '', note: s.note ?? '' })
})
const priceError = computed(() => terms.custom_price && !/^\d{1,16}(\.\d{1,2})?$/.test(terms.custom_price) ? 'Angka, maks 2 desimal' : undefined)

async function saveTerms() {
  const s = sub.value!
  const body: Record<string, unknown> = {}
  if (terms.auto_renew !== s.auto_renew) body.auto_renew = terms.auto_renew
  if (terms.end) body[s.status === 'trialing' ? 'trial_ends_at' : 'current_period_end'] = new Date(`${terms.end}T00:00:00`).toISOString()
  if (terms.custom_price !== (s.custom_price ?? '')) body.custom_price = terms.custom_price || null
  if (terms.note.trim() !== (s.note ?? '')) body.note = terms.note.trim()
  if (Object.keys(body).length) await act(() => api.patch(base.value, body), 'Ketentuan disimpan')
}

async function cancel(atPeriodEnd: boolean) {
  const s = sub.value!
  const ok = await confirm({
    title: atPeriodEnd ? 'Batalkan di akhir periode?' : 'Batalkan sekarang?',
    description: atPeriodEnd ? `Langganan berhenti ${formatDate(s.current_period_end)}.` : 'Company langsung kehilangan haknya.',
    confirmLabel: 'Batalkan langganan',
    danger: true,
    typeToConfirm: atPeriodEnd ? undefined : s.plan_code,
  })
  if (ok) act(() => api.post(`${base.value}/cancel`, { at_period_end: atPeriodEnd }), atPeriodEnd ? 'Pembatalan dijadwalkan' : 'Langganan dibatalkan')
}

const visibleUsage = computed(() => usage.value.filter(u => u.granted || Number(u.used) > 0))
</script>

<template>
  <AppPage
    :title="sub?.company_name ?? 'Langganan'"
    :breadcrumbs="[{ label: 'Langganan', icon: 'i-lucide-package', to: '/admin/subscriptions' }, { label: sub?.company_name ?? '…' }]"
    narrow
  >
    <UAlert v-if="error" color="error" variant="subtle" :title="error" />
    <USkeleton v-else-if="!sub" class="h-48 w-full" />
    <template v-else>
      <SectionCard :title="sub.solution_name">
        <template v-if="live" #actions>
          <UButton size="sm" :disabled="busy" @click="openChange">Ganti plan</UButton>
          <UButton
            v-if="sub.cancel_at_period_end || sub.status === 'past_due'"
            size="sm"
            variant="outline"
            :loading="busy"
            @click="act(() => api.post(`${base}/reactivate`), 'Langganan dilanjutkan')"
          >
            Lanjutkan
          </UButton>
        </template>
        <dl class="grid gap-4 text-sm sm:grid-cols-3">
          <div><dt class="text-muted">Plan</dt><dd class="mt-1 font-medium text-highlighted">{{ sub.plan_name }}</dd></div>
          <div><dt class="text-muted">Status</dt><dd class="mt-1"><StatusBadge :status="sub.status" /></dd></div>
          <div><dt class="text-muted">Harga</dt><dd class="mt-1">{{ formatPrice(sub.price_at_purchase, sub.currency) }}<template v-if="sub.custom_price"> (khusus)</template></dd></div>
          <div><dt class="text-muted">Siklus</dt><dd class="mt-1 font-mono text-xs">{{ sub.billing_cycle }}</dd></div>
          <div><dt class="text-muted">Periode</dt><dd class="mt-1">{{ formatDate(sub.current_period_start) }} – {{ formatDate(sub.current_period_end) }}</dd></div>
          <div v-if="sub.trial_ends_at"><dt class="text-muted">Akhir uji coba</dt><dd class="mt-1">{{ formatDate(sub.trial_ends_at) }}</dd></div>
          <div v-if="sub.canceled_at"><dt class="text-muted">Berhenti</dt><dd class="mt-1">{{ formatDate(sub.canceled_at) }}</dd></div>
        </dl>
        <UAlert v-if="sub.paused_at" color="warning" variant="subtle" icon="i-lucide-pause" title="Dijeda karena company ditangguhkan" />
        <UAlert v-if="sub.cancel_at_period_end" color="warning" variant="subtle" :title="`Berhenti ${formatDate(sub.current_period_end)}`" />
        <UAlert
          v-if="sub.scheduled_change"
          color="info"
          variant="subtle"
          :title="`Berganti ke ${sub.scheduled_change.plan_name} pada ${formatDate(sub.scheduled_change.effective_at)}`"
          :actions="[{ label: 'Batalkan perubahan', color: 'neutral', variant: 'outline', disabled: busy, onClick: () => { act(() => api.post(`${base}/scheduled-change/cancel`), 'Perubahan plan dibatalkan') } }]"
        />
      </SectionCard>

      <SectionCard v-if="visibleUsage.length" title="Pemakaian">
        <UsageList :items="visibleUsage" />
      </SectionCard>

      <SubscriptionAddonsCard :subscription="sub" :live="live" @changed="load" />
      <OverrideCard :company-id="sub.company_id" :solution-id="sub.solution_id" @changed="load" />

      <SectionCard v-if="live" title="Ketentuan">
        <form class="space-y-4" @submit.prevent="saveTerms">
          <USwitch v-model="terms.auto_renew" label="Perpanjang otomatis" description="Matikan untuk kontrak dengan tanggal akhir." />
          <div class="grid gap-4 sm:grid-cols-2">
            <UFormField :label="sub.status === 'trialing' ? 'Akhir uji coba baru' : 'Akhir periode baru'" help="Kosong = tidak diubah.">
              <UInput v-model="terms.end" type="date" class="w-full" />
            </UFormField>
            <UFormField label="Harga khusus" help="Kosong = harga plan." :error="priceError">
              <UInput v-model="terms.custom_price" inputmode="decimal" class="w-full" />
            </UFormField>
          </div>
          <UFormField label="Catatan internal" help="Hanya terlihat platform admin.">
            <UTextarea v-model="terms.note" :rows="2" maxlength="2000" class="w-full" />
          </UFormField>
          <UButton type="submit" :loading="busy" :disabled="!!priceError">Simpan ketentuan</UButton>
        </form>
      </SectionCard>

      <SectionCard v-if="live" title="Batalkan langganan" description="Riwayat langganan tetap tersimpan.">
        <template #actions>
          <UButton v-if="!sub.cancel_at_period_end && sub.status !== 'past_due'" size="sm" color="neutral" variant="outline" :disabled="busy" @click="cancel(true)">Di akhir periode</UButton>
          <UButton size="sm" color="error" variant="outline" :disabled="busy" @click="cancel(false)">Sekarang</UButton>
        </template>
      </SectionCard>
    </template>

    <UModal v-model:open="planOpen" title="Ganti plan">
      <template #body>
        <form class="space-y-4" @submit.prevent="submitChange()">
          <UFormField label="Plan">
            <USelect v-model="change.plan_id" :items="plans.map(p => ({ label: p.is_public ? p.name : `${p.name} (non-publik)`, value: p.id }))" placeholder="Pilih plan" class="w-full" />
          </UFormField>
          <UFormField label="Siklus">
            <USelect v-model="change.cycle" :items="cycles.map(c => ({ label: cycleLabel(c.months), value: c.code }))" :disabled="!cycles.length" class="w-full" />
          </UFormField>
          <UFormField label="Berlaku">
            <URadioGroup v-model="change.effective" :items="effectiveItems" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="planOpen = false">Batal</UButton>
            <UButton type="submit" :loading="busy" :disabled="!change.plan_id">Ganti plan</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </AppPage>
</template>
