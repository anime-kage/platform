import { writable } from 'svelte/store';
import { browser } from '$app/environment';
import { api } from '$lib/api';
import type { Companion } from '$shared/types';

/**
 * The member's active Pokémon, the one that walks along the bottom of every
 * page. Loaded when someone signs in, and refreshed by the arcade whenever it
 * changes (a first egg, "Fă-l activ"). null for guests and for members with
 * none.
 */
export const activeCompanion = writable<Companion | null>(null);

const HIDDEN_KEY = 'ak-buddy-hidden';
const readHidden = () => {
  if (!browser) return false;
  try {
    return localStorage.getItem(HIDDEN_KEY) === '1';
  } catch {
    return false;
  }
};

/** Tucked away by its owner on this device; brought back from the Pokémoni page. */
export const buddyHidden = writable<boolean>(readHidden());

export function setBuddyHidden(hidden: boolean) {
  buddyHidden.set(hidden);
  try {
    if (hidden) localStorage.setItem(HIDDEN_KEY, '1');
    else localStorage.removeItem(HIDDEN_KEY);
  } catch {
    /* private mode */
  }
}

export async function refreshCompanion() {
  try {
    activeCompanion.set((await api.getActiveCompanion()).data);
  } catch {
    /* decoration only: the site works the same without it */
  }
}
