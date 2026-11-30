<script lang="ts">
  import { wrappedAvailable, wrappedSeen, markWrappedSeen, wrappedStoryOpen, wrappedEligible, loadWrappedEligibility } from '$lib/wrapped';
  import WrappedStory from '$lib/components/WrappedStory.svelte';
  import '$lib/styles/tokens.css';
  import '$lib/styles/base.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { authStore } from '$lib/stores/auth';
  import { notifications } from '$lib/stores/notifications';
  import { chatOpen } from '$lib/stores/chat';
  import Header from '$lib/components/Header.svelte';
  import Footer from '$lib/components/Footer.svelte';
  import Toast from '$lib/components/Toast.svelte';
  import ChatPanel from '$lib/components/ChatPanel.svelte';
  import MobileNav from '$lib/components/MobileNav.svelte';
  import HalloweenDecor from '$lib/components/HalloweenDecor.svelte';
  import ChristmasDecor from '$lib/components/ChristmasDecor.svelte';
  import CompanionBuddy from '$lib/components/CompanionBuddy.svelte';
  import { activeCompanion, buddyHidden, refreshCompanion } from '$lib/stores/companion';
  import { theme } from '$lib/stores/theme';

  let { children } = $props();

  // an open chat docks: the page makes room for it instead of being covered —
  // matters most on the team pages (admin/translate/verify/publish), where the
  // right edge is a working column, but nothing should sit under the drawer
  const auth = $derived($authStore);
  // Routes that suppress the chat drawer.
  //
  // Empty on purpose. /arcade was listed while its layout put a panel in the
  // right column, which is exactly where the drawer docks; that layout is now
  // a full-width tab view with the profile as a strip along the top, so there
  // is nothing to collide with.
  //
  // Kept as a list rather than deleted: when a route does need the right edge
  // it belongs here, and hiding it this way is safe. Unmounting the component
  // instead tears down its EventSource and re-runs four effects on every
  // navigation in and out of the route.
  const CHAT_FREE: string[] = [];
  const chatHidden = $derived(CHAT_FREE.some((r) => page.url.pathname.startsWith(r)));
  const chatDocked = $derived(auth.isAuthenticated && $chatOpen && !chatHidden);
  // The Halloween ghosts and bats and the Christmas snow stay off the anime and
  // episode pages, where they moved about beside the player, and the Pokémon
  // sits still there.
  const stillDecor = $derived((page.route.id ?? '').startsWith('/anime/[id]'));


  onMount(async () => {
    await authStore.init();
  });

  // Anime-Kage Wrapped opens by itself once, over the page: the first time a
  // member lands on /home while it is offered (right after logging in,
  // usually). Only on /home, so a shared link to anything else is never
  // interrupted.
  // Only for members with enough watching this year (lib/wrapped.ts).
  $effect(() => {
    const u = auth.user;
    if (u && wrappedAvailable(u.role, page.url.hostname)) loadWrappedEligibility(u.id);
  });
  $effect(() => {
    const u = auth.user;
    if (!u || page.url.pathname !== '/home') return;
    if (!wrappedAvailable(u.role, page.url.hostname) || wrappedSeen(u.id)) return;
    if ($wrappedEligible !== true) return;
    markWrappedSeen(u.id);
    wrappedStoryOpen.set(true);
  });

  // The site is invite-only, so a guest gets the landing page and the auth flow
  // and nothing else. Listed as exact paths rather than prefixes: a new public
  // route then has to be added here on purpose instead of inheriting access
  // because it happened to sit under a permitted prefix.
  //
  // Note what this is and is not. It gates the UI; it is not the data boundary.
  // The catalog and community endpoints answer unauthenticated requests (see
  // router.go's optionalAuth routes), so this stops people browsing the site,
  // not a script reading /api/anime directly. Closing that is a backend change.
  const GUEST_PATHS = new Set([
    '/',
    '/login',
    '/register',
    '/parola-uitata',
    '/reseteaza-parola'
  ]);

  $effect(() => {
    // isLoading covers both SSR and the gap before authStore.init() resolves —
    // redirecting during it would bounce a signed-in member on every cold load.
    if (auth.isLoading || auth.isAuthenticated) return;
    if (GUEST_PATHS.has(page.url.pathname)) return;
    // a public series page (see anime/[id]/+page.server.ts)
    if (page.data?.guest) return;
    // a 404 stays a 404 (see +layout.server.ts); its page links home anyway
    if (page.route.id === null) return;
    // A member whose login ran out goes to the login form and returns to this
    // page afterwards; a stranger still gets the front door.
    const back = encodeURIComponent(page.url.pathname + page.url.search);
    goto(auth.expired ? `/login?redirect=${back}` : '/', { replaceState: true });
  });

  // Poll the unread badge while signed in; tear it down on logout so a guest
  // (or the next account) doesn't inherit stale counts.
  $effect(() => {
    if (auth.isAuthenticated) notifications.start();
    else notifications.stop();
  });

  // The member's Pokémon, walking along the bottom of the page. Members only:
  // it never appears to a guest, or on a page a guest can see.
  $effect(() => {
    if (auth.isAuthenticated) refreshCompanion();
    else activeCompanion.set(null);
  });
</script>

<div class="app-shell" class:chat-docked={chatDocked}>
  <Header />
  <main>
    {@render children()}
  </main>
  <Footer />
  <Toast />
  {#if $theme === 'halloween'}<HalloweenDecor still={stillDecor} />{/if}
  {#if $theme === 'christmas'}<ChristmasDecor still={stillDecor} {chatDocked} />{/if}
  {#if auth.isAuthenticated && $activeCompanion && !$buddyHidden}
    <!-- the theme is in the key: the Christmas tree moves its starting point -->
    {#key `${$activeCompanion.shown.id}-${$theme}`}<CompanionBuddy companion={$activeCompanion} still={stillDecor} />{/key}
  {/if}
  <div class="chat-slot" class:chat-off={chatHidden}><ChatPanel /></div>
  <MobileNav />
  {#if $wrappedStoryOpen && auth.isAuthenticated && $wrappedEligible}<WrappedStory />{/if}
</div>

<style>
  .app-shell {
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
  }
  main {
    flex: 1;
  }
  /* The chat docks down to 1100px: `main` gives up 340px and the page keeps
     a real column beside it (1026px on a 1366 laptop). That squeeze used to
     break the grids — not because 1026px is too narrow, but because their
     `1fr` tracks had min-width:auto and refused to shrink below their
     content, so they overflowed instead of reflowing. The tracks are
     minmax(0, 1fr) now and the squeeze is harmless. Below 1100px the
     leftover column would be under ~760px, so the panel overlays instead
     (see ChatPanel). The header keeps full width above the drawer. */
  /* The panel positions itself; this wrapper only exists so a route can switch
     it off without unmounting it. */
  .chat-slot { display: contents; }
  .chat-slot.chat-off { display: none; }

  @media (min-width: 1100px) {
    .app-shell.chat-docked main {
      padding-right: var(--chat-w);
    }
  }
</style>
