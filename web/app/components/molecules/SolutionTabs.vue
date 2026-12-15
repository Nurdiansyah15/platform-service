<script setup lang="ts">
import type { SolutionResponse } from '~/types/api'

// Pilihan solution berupa deretan tab (tombol), selalu terlihat dan turun ke baris berikutnya
// bila tidak muat. Tersimpan di query URL (?solution=) agar tetap terpilih saat kembali.
// Default: solution pertama selain console (role produk yang biasanya dicari).
const model = defineModel<string | undefined>()
const emit = defineEmits<{ loaded: [solutions: SolutionResponse[]] }>()

const { t } = useI18n()
const api = useApi()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const solutions = ref<SolutionResponse[]>([])
const loading = ref(false)

onMounted(async () => {
  loading.value = true
  try {
    const res = await api.get<SolutionResponse[]>('/api/v1/solutions', { query: { limit: 100 } })
    solutions.value = res.data
    emit('loaded', res.data)
    const fromQuery = typeof route.query.solution === 'string' ? route.query.solution : undefined
    const valid = (id?: string) => !!id && res.data.some(s => s.id === id)
    if (valid(fromQuery)) model.value = fromQuery
    else if (!valid(model.value)) model.value = (res.data.find(s => s.id !== auth.solution?.id) ?? res.data[0])?.id
  } finally {
    loading.value = false
  }
})

watch(model, (id) => {
  if (id && route.query.solution !== id) router.replace({ query: { ...route.query, solution: id } })
})
</script>

<template>
  <div
    role="tablist"
    :aria-label="t('solutionTabs.label')"
    class="flex w-full flex-wrap items-center gap-1 rounded-lg border border-default bg-default p-1"
  >
    <template v-if="loading && !solutions.length">
      <USkeleton v-for="i in 4" :key="i" class="h-8 w-24 rounded-md" />
    </template>
    <UButton
      v-for="s in solutions"
      v-else
      :key="s.id"
      role="tab"
      :aria-selected="model === s.id"
      size="sm"
      :color="model === s.id ? 'primary' : 'neutral'"
      :variant="model === s.id ? 'soft' : 'ghost'"
      :title="s.code"
      @click="model = s.id"
    >
      {{ s.name }}
    </UButton>
  </div>
</template>
