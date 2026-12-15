import type { NavigationMenuItem } from '@nuxt/ui'
import type { MaybeRefOrGetter } from 'vue'

/**
 * Menu section kelola company (satu sumber). Member: di sidebar (layouts/default.vue).
 * Platform admin: tab di atas halaman (CompanyPage), seperti SolutionPage.
 */
export function useCompanyNav(companyId: MaybeRefOrGetter<string | null | undefined>) {
  const perms = useCompanyPermissions(companyId)
  return computed<NavigationMenuItem[]>(() => {
    const cid = toValue(companyId)
    if (!cid) return []
    const base = `/companies/${cid}`
    return [
      { label: tr('nav.overview'), icon: 'i-lucide-gauge', to: base, exact: true },
      { label: tr('nav.members'), icon: 'i-lucide-users', to: `${base}/members` },
      { label: tr('nav.branches'), icon: 'i-lucide-git-branch', to: `${base}/branches` },
      { label: tr('nav.roles'), icon: 'i-lucide-shield', to: `${base}/roles` },
      { label: tr('nav.subscriptions'), icon: 'i-lucide-package', to: `${base}/subscriptions` },
      ...(perms.can('audit.read') ? [{ label: tr('nav.audit'), icon: 'i-lucide-scroll-text', to: `${base}/audit` }] : []),
      { label: tr('nav.settings'), icon: 'i-lucide-settings', to: `${base}/settings` },
    ]
  })
}
