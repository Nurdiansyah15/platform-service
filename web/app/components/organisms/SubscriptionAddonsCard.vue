<script setup lang="ts">
import type { AddonResponse, SubscriptionAddonResponse, SubscriptionResponse } from '~/types/api'

// Add-on yang terpasang di langganan (platform admin).
const props = defineProps<{ subscription: SubscriptionResponse; live: boolean }>()
const emit = defineEmits<{ changed: [] }>()

const { t } = useI18n()
const api = useApi()
const fetchAll = useFetchAll()
const toast = useToast()
const { toastError } = useApiError()
const { confirm } = useConfirm()

const base = computed(() => `/api/v1/subscriptions/${props.subscription.id}/addons`)
const items = ref<SubscriptionAddonResponse[]>([])
const addons = ref<AddonResponse[]>([])
async function load() {
  try {
    const [a, all] = await Promise.all([
      api.get<SubscriptionAddonResponse[]>(base.value),
      fetchAll<AddonResponse>(`/api/v1/solutions/${props.subscription.solution_id}/addons`, { is_active: true }),
    ])
    items.value = a.data.filter(i => i.status === 'active')
    addons.value = all
  } catch (err) {
    toastError(err, t('subscriptionAddonsCard.toast.loadFailed'))
  }
}
watch(base, load, { immediate: true })

const available = computed(() => addons.value.filter(a => !items.value.some(i => i.addon_id === a.id)))
const open = ref(false)
const editing = ref<SubscriptionAddonResponse | null>(null)
const state = reactive({ addon_id: '', quantity: 1 })
const saving = ref(false)

function openForm(i: SubscriptionAddonResponse | null) {
  editing.value = i
  Object.assign(state, { addon_id: i?.addon_id ?? available.value[0]?.id ?? '', quantity: i?.quantity ?? 1 })
  open.value = true
}

async function act(fn: () => Promise<unknown>, done: string) {
  saving.value = true
  try {
    await fn()
    toast.add({ title: done, color: 'success' })
    open.value = false
    await load()
    emit('changed')
  } catch (err) {
    toastError(err)
  } finally {
    saving.value = false
  }
}

const save = () => act(
  () => editing.value
    ? api.patch(`${base.value}/${editing.value.id}`, { quantity: state.quantity })
    : api.post(base.value, { addon_id: state.addon_id, quantity: state.quantity }),
  editing.value ? t('subscriptionAddonsCard.toast.quantityChanged') : t('subscriptionAddonsCard.toast.added'))

async function remove(i: SubscriptionAddonResponse) {
  const ok = await confirm({ title: t('subscriptionAddonsCard.confirm.removeTitle', { name: i.addon_name }), description: t('subscriptionAddonsCard.confirm.removeDescription'), confirmLabel: t('subscriptionAddonsCard.confirm.removeLabel'), danger: true })
  if (ok) act(() => api.del(`${base.value}/${i.id}`), t('subscriptionAddonsCard.toast.removed'))
}
</script>

<template>
  <SectionCard :title="t('subscriptionAddonsCard.title')">
    <template v-if="live && available.length" #actions>
      <UButton size="sm" variant="outline" icon="i-lucide-plus" @click="openForm(null)">{{ t('subscriptionAddonsCard.attach') }}</UButton>
    </template>
    <p v-if="!items.length" class="text-sm text-muted">{{ t('subscriptionAddonsCard.empty') }}</p>
    <ul v-else class="divide-y divide-default text-sm">
      <li v-for="i in items" :key="i.id" class="flex items-center justify-between gap-2 py-2">
        <span class="text-highlighted">{{ i.addon_name }} × {{ i.quantity }}</span>
        <div v-if="live" class="flex gap-1">
          <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-pencil" :aria-label="t('subscriptionAddonsCard.editAria', { name: i.addon_name })" @click="openForm(i)" />
          <UButton size="sm" color="neutral" variant="ghost" icon="i-lucide-trash-2" :aria-label="t('subscriptionAddonsCard.removeAria', { name: i.addon_name })" @click="remove(i)" />
        </div>
      </li>
    </ul>
    <UModal v-model:open="open" :title="editing ? editing.addon_name : t('subscriptionAddonsCard.attachTitle')">
      <template #body>
        <form class="space-y-4" @submit.prevent="save">
          <UFormField v-if="!editing" :label="t('subscriptionAddonsCard.title')">
            <USelect v-model="state.addon_id" :items="available.map(a => ({ label: a.name, value: a.id }))" class="w-full" />
          </UFormField>
          <UFormField :label="t('subscriptionAddonsCard.quantity')">
            <UInputNumber v-model="state.quantity" :min="1" :max="1000000" class="w-40" />
          </UFormField>
          <div class="flex justify-end gap-2 pt-2">
            <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
            <UButton type="submit" :loading="saving" :disabled="!state.addon_id">{{ t('common.save') }}</UButton>
          </div>
        </form>
      </template>
    </UModal>
  </SectionCard>
</template>
