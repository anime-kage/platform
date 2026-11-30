import { writable, get } from 'svelte/store';
import { browser } from '$app/environment';

export type Theme = 'dark' | 'light' | 'sakura' | 'halloween' | 'christmas';

/** Free for everyone, in the order the toggle button walks them. */
export const FREE_THEMES: Theme[] = ['dark', 'light', 'sakura'];

/** Bought in the arcade shop: only in the cycle for members who own them. */
const SHOP_THEMES: Theme[] = ['halloween', 'christmas'];

/**
 * Shop themes that are everyone's default for a season, free, then go back to
 * being for buyers only. Halloween 2026: October; Christmas: 1
 * December to 7 January.
 *
 * During its season a theme is what the site opens in, unless the visitor
 * picked a theme themselves since that season began (recorded under
 * SEASON_KEY, so a choice made before it, often just "dark" by habit, does not
 * keep anyone out of it). app.html repeats this list for the first paint: keep
 * the two in step.
 */
export const SEASONS: { theme: Theme; key: string; from: number; until: number }[] = [
  {
    theme: 'halloween',
    key: 'halloween-2026',
    from: Date.parse('2026-10-01T00:00:00+03:00'),
    until: Date.parse('2026-11-01T00:00:00+02:00')
  },
  {
    theme: 'christmas',
    key: 'christmas-2026',
    from: Date.parse('2026-12-01T00:00:00+02:00'),
    until: Date.parse('2027-01-08T00:00:00+02:00')
  }
];
const SEASON_KEY = 'ak-theme-season';
/** The season running now, if any. */
export const currentSeason = () => {
  const now = Date.now();
  return SEASONS.find((s) => now >= s.from && now < s.until);
};
export const inSeason = (theme: Theme) => currentSeason()?.theme === theme;

/** Dark is the default and carries no attribute, so the CSS stays the base. */
const attrFor = (t: Theme) => (t === 'dark' ? null : t);

const isTheme = (v: string | null): v is Theme =>
  v === 'light' || v === 'sakura' || v === 'halloween' || v === 'christmas' || v === 'dark';

const read = (): Theme => {
  if (!browser) return 'dark';
  const a = document.documentElement.getAttribute('data-theme');
  return isTheme(a) ? a : 'dark';
};

// app.html applies the saved theme before first paint; this store just
// mirrors it for the UI and handles cycling.
export const theme = writable<Theme>(read());

/** Shop themes the signed-in member owns. Filled from /api/auth/me. */
export const ownedThemes = writable<Theme[]>([]);

/** Every theme this member can pick, in toggle order. */
export function availableThemes(): Theme[] {
  const owned = get(ownedThemes);
  return [...FREE_THEMES, ...SHOP_THEMES.filter((t) => owned.includes(t) || inSeason(t))];
}

export function setTheme(next: Theme) {
  if (browser) {
    const attr = attrFor(next);
    if (attr) document.documentElement.setAttribute('data-theme', attr);
    else document.documentElement.removeAttribute('data-theme');
    try {
      localStorage.setItem('ak-theme', next);
      // a choice made during the season is the visitor's own and is kept
      const season = currentSeason();
      if (season) localStorage.setItem(SEASON_KEY, season.key);
    } catch {
      /* private mode */
    }
  }
  theme.set(next);
}

/** Cycles dark → light → sakura (→ any bought theme) → dark. */
export function toggleTheme() {
  const list = availableThemes();
  const now = get(theme);
  setTheme(list[(list.indexOf(now) + 1) % list.length]);
}

/**
 * Called whenever we learn who is signed in. A shop theme saved in this
 * browser but not owned by whoever is here now (signed out, another account on
 * the same computer) goes back to the default rather than staying free.
 */
export function syncOwnedThemes(owned: string[] | undefined | null) {
  const list = (owned ?? []).filter((t): t is Theme => SHOP_THEMES.includes(t as Theme));
  ownedThemes.set(list);
  const now = get(theme);
  if (SHOP_THEMES.includes(now) && !list.includes(now) && !inSeason(now)) setTheme('dark');
}
