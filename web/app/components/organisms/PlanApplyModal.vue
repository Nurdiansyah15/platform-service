<script setup lang="ts">
import type { ApplyPlanResponse, PlanResponse } from '~/types/api'

// Menerapkan benefit plan ke langganan berjalan, didahului laporan dampaknya.
const plan = defineModel<PlanResponse | null>('plan', { default: null })
const open = computed({ get: () => !!plan.value, set: (v) => { if (!v) plan.value = null } })

const { t } = useI18n()
const api = useApi()
const toast = useToast()
const { toastError } = useApiError()
const report = ref<ApplyPlanResponse | null>(null)
const saving = ref(false)

const run = async (id: string, dryRun: boolean) =>
  (await api.post<ApplyPlanResponse>(`/api/v1/plans/${id}/apply`, { dry_run: dryRun })).data

watch(plan, async (p) => {
  report.value = null
  if (!p) return
  try {
    const res = await run(p.id, true)
    if (plan.value?.id === p.id) report.value = res
  } catch (err) {
    plan.value = null
    toastError(err, t('planApplyModal.toast.checkFailed'))
  }
})

async function apply() {
  if (!plan.value) return
  saving.value = true
  try {
    const res = await run(plan.value.id, false)
    toast.add({ title: t('planApplyModal.toast.applied', { n: res.changed }, res.changed), color: 'success' })
    plan.value = null
  } catch (err) {
    toastError(err, t('planApplyModal.toast.applyFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal v-model:open="open" :title="t('planApplyModal.title')" :description="plan?.name">
    <template #body>
      <USkeleton v-if="!report" class="h-24 w-full" />
      <div v-else class="space-y-4">
        <p class="text-sm">
          {{ t('planApplyModal.summary', { changed: report.changed, total: report.subscriptions }, report.subscriptions) }}
        </p>
        <UAlert
          v-if="report.reduced_count"
          color="warning"
          variant="subtle"
          icon="i-lucide-triangle-alert"
          :title="t('planApplyModal.reduced', { n: report.reduced_count }, report.reduced_count)"
        />
        <ul v-if="report.reduced.length" class="max-h-64 space-y-2 overflow-y-auto text-sm">
          <li v-for="r in report.reduced" :key="r.subscription_id">
            <p class="font-medium text-highlighted">{{ r.company_name }}</p>
            <p v-for="b in r.benefits" :key="b.code" class="text-muted">
              <span class="font-mono">{{ b.code }}</span>: {{ benefitValueLabel(b.from) }} → {{ benefitValueLabel(b.to) }}
            </p>
          </li>
        </ul>
        <p v-if="report.reduced_count > report.reduced.length" class="text-xs text-muted">
          {{ t('planApplyModal.showing', { shown: report.reduced.length, total: report.reduced_count }, report.reduced_count) }}
        </p>
        <div class="flex justify-end gap-2 pt-2">
          <UButton color="neutral" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UButton>
          <UButton :color="report.reduced_count ? 'error' : 'primary'" :disabled="!report.changed" :loading="saving" @click="apply">
            {{ t('planApplyModal.apply') }}
          </UButton>
        </div>
      </div>
    </template>
  </UModal>
</template>
