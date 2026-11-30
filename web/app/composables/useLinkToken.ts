/**
 * Token sekali pakai dari fragment URL (#token=...). Fragment tidak dikirim ke server; langsung
 * dihapus dari address bar agar tidak tertinggal di riwayat browser.
 */
export function useLinkToken() {
  const token = ref(new URLSearchParams(window.location.hash.slice(1)).get('token') ?? '')
  onMounted(() => {
    if (window.location.hash) history.replaceState(history.state, '', window.location.pathname + window.location.search)
  })
  return token
}
