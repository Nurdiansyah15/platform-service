/** Identifier akun; ketiganya boleh kosong, minimal satu terisi (dijaga server). */
export interface Identifiers {
  email?: string | null
  phone?: string | null
  username?: string | null
}

/** Identifier utama untuk ditampilkan di bawah nama. */
export function identifierOf(u?: Identifiers | null): string {
  return u?.email || u?.username || u?.phone || '—'
}

export interface IdentifierForm {
  email: string
  phone: string
  username: string
}

/** Validasi ringan di form; server tetap penentu (normalisasi & keunikan). */
export function validateIdentifiers(f: IdentifierForm): { name: string; message: string }[] {
  const email = f.email.trim()
  const phone = f.phone.trim()
  const username = f.username.trim()
  if (!email && !phone && !username) return [{ name: 'email', message: 'Isi minimal satu: email, telepon, atau username' }]
  const errors: { name: string; message: string }[] = []
  if (email && !/^\S+@\S+\.\S+$/.test(email)) errors.push({ name: 'email', message: 'Format email tidak valid' })
  if (phone && !/^[+(]?[\d\s().-]{8,20}$/.test(phone)) errors.push({ name: 'phone', message: 'Nomor telepon tidak valid' })
  if (username && !/^[a-z][a-z0-9._-]{2,49}$/i.test(username)) {
    errors.push({ name: 'username', message: '3–50 karakter, diawali huruf; hanya huruf, angka, titik, _ atau -' })
  }
  return errors
}

/** Identifier terisi saja, untuk membuat akun. */
export function filledIdentifiers(f: IdentifierForm): Partial<IdentifierForm> {
  return Object.fromEntries(
    (['email', 'phone', 'username'] as const).map(k => [k, f[k].trim()] as const).filter(([, v]) => v),
  )
}

/** Identifier yang berubah dari nilai sekarang ('' = dikosongkan). */
export function changedIdentifiers(f: IdentifierForm, current: Identifiers): Partial<IdentifierForm> {
  return Object.fromEntries(
    (['email', 'phone', 'username'] as const).map(k => [k, f[k].trim()] as const).filter(([k, v]) => v !== (current[k] ?? '')),
  )
}
