<script setup lang="ts">
import type { SolutionResponse } from '~/types/api'

// Pilihan solution berupa deretan tab (tombol), selalu terlihat dan turun ke baris berikutnya
// bila tidak muat. Dua mode:
// - pilihan (bawaan): v-model, tersimpan di query URL (?solution=) agar tetap terpilih saat kembali;
//   default solution pertama selain console.
// - tautan (`to`): tiap tab menuju halaman solution itu (mis. id di path); v-model = solution halaman.
const props = defineProps<{
  /** Mode tautan: alamat halaman untuk solution. */
  to?: (solutionId: string) => string
  /** Sembunyikan solution console (bukan produk yang dilanggan). */
  excludeConsole?: boolean
  /** Hanya solution aktif. */
  activeOnly?: boolean
}>()
const model = defineModel<string | undefined>()
const emit = defineEmits<{ loaded: [solutions: SolutionResponse[]] }>()

const { t } = useI18n()
const fetchAll = useFetchAll()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const solutions = ref<SolutionResponse[]>([])
const loading = ref(false)

onMounted(async () => {
  loading.value = true
  try {
    const all = await fetchAll<SolutionResponse>('/api/v1/solutions')
    // Solution yang sedang dibuka tetap tampil walau tersaring (mis. langganan solution nonaktif).
    const list = all.filter(s => s.id === model.value
      || ((!props.activeOnly || s.status === 'active') && (!props.excludeConsole || s.id !== auth.solution?.id)))
    solutions.value = list
    emit('loaded', list)
    if (props.to) return
    const fromQuery = typeof route.query.solution === 'string' ? route.query.solution : undefined
    const valid = (id?: string) => !!id && list.some(s => s.id === id)
    if (valid(fromQuery)) model.value = fromQuery
    else if (!valid(model.value)) model.value = (list.find(s => s.id !== auth.solution?.id) ?? list[0])?.id
  } finally {
    loading.value = false
  }
})

watch(model, (id) => {
  if (props.to) return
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
      :to="to ? to(s.id) : undefined"
      @click="to ? undefined : (model = s.id)"
    >
      {{ s.name }}
    </UButton>
  </div>
</template>
