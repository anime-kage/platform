/**
 * The site's sections, shared by the header (desktop bar and tablet drawer)
 * and the phone tab bar's "Mai mult" sheet, so the two can never disagree
 * about what exists or who may see it.
 */
export interface NavItem {
  label: string;
  href: string;
}

export const navItems: NavItem[] = [
  { label: 'Home', href: '/home' },
  { label: 'Anime', href: '/anime' },
  { label: 'Manga', href: '/manga' },
  { label: 'Liste', href: '/liste' },
  { label: 'Cereri', href: '/cereri' },
  { label: 'Comunitate', href: '/comunitate' },
  { label: 'Arcade', href: '/arcade' }
];

/** The team's own pages, by role. */
export function roleNav(role: string | undefined): NavItem[] {
  const r = role ?? '';
  const items: NavItem[] = [];
  if (['translator', 'admin'].includes(r)) items.push({ label: 'Traduceri', href: '/translate' });
  if (['verifier', 'coordinator', 'moderator', 'admin'].includes(r)) items.push({ label: 'Verificare', href: '/verify' });
  if (['coordinator', 'admin'].includes(r)) items.push({ label: 'Publicare', href: '/publish' });
  if (['translator', 'moderator', 'admin'].includes(r)) items.push({ label: 'Admin', href: '/admin' });
  return items;
}
