// Anime-Kage Wrapped: when it is offered, whether this browser has shown it
// to a member yet, and whether the story is open right now. The API applies
// the same date rule (handler/wrapped.go).
import { writable } from 'svelte/store';
import { api } from '$lib/api';

/** The story overlay (WrappedStory.svelte, mounted by the root layout). */
export const wrappedStoryOpen = writable(false);

/** Members get it from 20 December; the menu entry and button stay until February. */
const OPEN = Date.parse('2026-12-20T00:00:00+02:00');
const CLOSE = Date.parse('2027-02-01T00:00:00+02:00');

/**
 * Whether to offer Wrapped. Before it opens, only admins on staging see it,
 * so it can be tried there without appearing on the live site early.
 */
export function wrappedAvailable(role: string | undefined, host: string): boolean {
  const now = Date.now();
  if (now >= OPEN && now < CLOSE) return true;
  return role === 'admin' && host.startsWith('staging.');
}

/**
 * Only members who did something this year get Wrapped: a new account would
 * open a story of zeros. Enough watching or enough Arcade play counts, since
 * some members come mostly for the games, and manga reading counts too. Below both there is no button, no
 * menu entry and no automatic opening.
 */
export const WRAPPED_MIN_EPISODES = 5;
export const WRAPPED_MIN_GAMES = 5;
export const WRAPPED_MIN_CHAPTERS = 5;

/** null until asked; asked once per member per visit, only while offered. */
export const wrappedEligible = writable<boolean | null>(null);
let askedFor: number | null = null;

export function loadWrappedEligibility(userId: number) {
  if (askedFor === userId) return;
  askedFor = userId;
  wrappedEligible.set(null);
  api
    .getWrapped()
    .then((r) =>
      wrappedEligible.set(
        (r.data?.episodes ?? 0) >= WRAPPED_MIN_EPISODES ||
          (r.data?.gamesPlayed ?? 0) >= WRAPPED_MIN_GAMES ||
          (r.data?.chapters ?? 0) >= WRAPPED_MIN_CHAPTERS
      )
    )
    .catch(() => wrappedEligible.set(false));
}

// Shown once by itself, then only on request. Per member and per browser.
const seenKey = (userId: number) => `ak-wrapped-2026-seen-${userId}`;

export function wrappedSeen(userId: number): boolean {
  try {
    return localStorage.getItem(seenKey(userId)) === '1';
  } catch {
    return true; // no storage: never push it on anyone
  }
}

export function markWrappedSeen(userId: number) {
  try {
    localStorage.setItem(seenKey(userId), '1');
  } catch {
    /* private mode */
  }
}
