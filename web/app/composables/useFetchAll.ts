/** Memuat seluruh halaman satu daftar. Untuk katalog yang jumlahnya terbatas (plan, benefit). */
export function useFetchAll() {
  const api = useApi()

  return async function fetchAll<T>(path: string, query: Record<string, unknown> = {}): Promise<T[]> {
    const out: T[] = []
    for (let page = 1; ; page++) {
      const res = await api.get<T[]>(path, { query: { ...query, page, limit: 100 } })
      out.push(...res.data)
      if (!res.meta || page >= res.meta.total_pages) return out
    }
  }
}
