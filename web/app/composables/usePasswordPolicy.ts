interface PasswordPolicy {
  min_length: number
  max_bytes: number
  passphrase_min_length: number
  history: number
  /** Pendaftaran mandiri dibuka. */
  registration_open: boolean
}

const FALLBACK: PasswordPolicy = { min_length: 12, max_bytes: 72, passphrase_min_length: 20, history: 5, registration_open: false }

/**
 * Aturan password dari server (GET /auth/password/policy), untuk petunjuk dan validasi form.
 * Server tetap penentu; riwayat password hanya bisa diperiksa di sana.
 */
export function usePasswordPolicy() {
  const policy = useState<PasswordPolicy>('password-policy', () => FALLBACK)
  const loaded = useState('password-policy-loaded', () => false)

  async function load() {
    if (loaded.value) return
    loaded.value = true
    try {
      policy.value = (await apiFetch<PasswordPolicy>('/api/v1/auth/password/policy')).data
    } catch {
      loaded.value = false
    }
  }
  onMounted(load)

  const hint = computed(() =>
    `Minimal ${policy.value.min_length} karakter, gabungan huruf dan angka/simbol (atau frasa minimal ${policy.value.passphrase_min_length} karakter).`)

  /** Pesan error, atau '' bila memenuhi aturan. */
  function check(password: string): string {
    const p = policy.value
    const length = [...password].length
    if (length < p.min_length) return `Minimal ${p.min_length} karakter`
    if (new TextEncoder().encode(password).length > p.max_bytes) return 'Password terlalu panjang'
    if (length >= p.passphrase_min_length) return ''
    if (!/\p{L}/u.test(password) || !/[\p{Nd}\p{P}\p{S}]/u.test(password)) return 'Gabungkan huruf dengan angka atau simbol'
    return ''
  }

  return { policy, hint, check }
}
