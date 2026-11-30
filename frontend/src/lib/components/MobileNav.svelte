<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { authStore } from '$lib/stores/auth';
  import { chatOpen, toggleChat } from '$lib/stores/chat';
  import { theme, toggleTheme } from '$lib/stores/theme';
  import { navItems, roleNav } from '$lib/nav';
  import BottomSheet from './BottomSheet.svelte';

  // The phone's tab bar (November 2026): the five places a member goes most,
  // always under the thumb, the way streaming apps do it. It replaces the
  // header's ☰ drawer on phones; everything the drawer held is one tap away
  // under "Mai mult". Above 640px it is not shown and the header is unchanged.

  const auth = $derived($authStore);
  let moreOpen = $state(false);

  const path = $derived(page.url.pathname);
  const on = (href: string) => path === href || path.startsWith(href + '/');

  // the drawer's sections, minus the one that is already a tab
  const more = $derived([
    ...navItems.filter((n) => n.href !== '/home'),
    { label: 'Calendar', href: '/calendar' },
    { label: 'Istoric', href: '/istoric' },
    { label: 'Notificări', href: '/notificari' },
    { label: 'Profil', href: '/profile' }
  ]);
  const team = $derived(roleNav(auth.user?.role));
  const moreActive = $derived(
    moreOpen || [...more, ...team].some((n) => on(n.href))
  );

  function openChat() {
    moreOpen = false;
    if (!$chatOpen) toggleChat();
  }
  function closeChat() {
    if ($chatOpen) toggleChat();
  }

  // only the themes every build has; a seasonal one falls back to its id
  const THEME_RO: Record<string, string> = {
    dark: 'întunecată', light: 'luminoasă', sakura: 'sakura', halloween: 'Halloween'
  };

  async function logout() {
    moreOpen = false;
    await authStore.logout();
    goto('/');
  }

  // Publishes the bar's height so page content, the footer and the companion
  // keep clear of it. Only while a member is signed in: a guest has no bar.
  $effect(() => {
    if (typeof document === 'undefined') return;
    document.documentElement.classList.toggle('has-tabbar', auth.isAuthenticated);
    return () => document.documentElement.classList.remove('has-tabbar');
  });
</script>

{#if auth.isAuthenticated}
  <nav class="tabbar" aria-label="Navigare rapidă">
    <a class="tab" class:on={on('/home') && !$chatOpen} href="/home" onclick={closeChat} aria-current={on('/home') ? 'page' : undefined}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 10.5 12 4l8 6.5V20h-5.5v-5.5h-5V20H4z" /></svg>
      <span>Acasă</span>
    </a>
    <a class="tab" class:on={on('/cauta') && !$chatOpen} href="/cauta" onclick={closeChat} aria-current={on('/cauta') ? 'page' : undefined}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="m16 16 4.5 4.5" /></svg>
      <span>Caută</span>
    </a>
    <a class="tab" class:on={on('/lista') && !$chatOpen} href="/lista" onclick={closeChat} aria-current={on('/lista') ? 'page' : undefined}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 4h10a1 1 0 0 1 1 1v15l-6-3.8L6 20V5a1 1 0 0 1 1-1z" /></svg>
      <span>Lista mea</span>
    </a>
    <button class="tab" class:on={$chatOpen} onclick={openChat} aria-pressed={$chatOpen}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 5h14a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H10l-4.5 3.5V17H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z" /></svg>
      <span>Chat</span>
    </button>
    <button class="tab" class:on={moreActive && !$chatOpen} onclick={() => { closeChat(); moreOpen = true; }} aria-expanded={moreOpen}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="5.5" cy="12" r="1.4" /><circle cx="12" cy="12" r="1.4" /><circle cx="18.5" cy="12" r="1.4" /></svg>
      <span>Mai mult</span>
    </button>
  </nav>

  <BottomSheet bind:open={moreOpen} title="Mai mult">
    <div class="grid">
      {#each more as n (n.href)}
        <a class="item" class:on={on(n.href)} class:hl={n.href === '/arcade'} href={n.href} onclick={() => (moreOpen = false)}>{n.label}</a>
      {/each}
    </div>
    {#if team.length}
      <p class="sect">Echipă</p>
      <div class="grid">
        {#each team as n (n.href)}
          <a class="item team" class:on={on(n.href)} href={n.href} onclick={() => (moreOpen = false)}>{n.label}</a>
        {/each}
      </div>
    {/if}
    <div class="foot">
      <button class="row" onclick={toggleTheme}>Schimbă tema <span class="hint">acum: {THEME_RO[$theme] ?? $theme}</span></button>
      <button class="row out" onclick={logout}>Deconectare</button>
    </div>
  </BottomSheet>
{/if}

<style>
  .tabbar { display: none; }

  @media (max-width: 640px) {
    :global(html.has-tabbar) { --tabbar-h: calc(60px + env(safe-area-inset-bottom)); }
    :global(html.has-tabbar body) { padding-bottom: var(--tabbar-h); }
    /* A phone browser widens its layout to fit anything that overflows the
       screen, and the fixed bar then sits below the visible area (a 24px
       comment button did exactly that on the episode page). Clipped, one
       stray element can no longer take the navigation with it. */
    :global(html.has-tabbar),
    :global(html.has-tabbar body) { overflow-x: clip; }

    .tabbar {
      position: fixed;
      left: 0;
      right: 0;
      bottom: 0;
      z-index: 90;
      display: grid;
      grid-template-columns: repeat(5, 1fr);
      height: var(--tabbar-h);
      padding-bottom: env(safe-area-inset-bottom);
      background: color-mix(in srgb, var(--surface-base) 94%, transparent);
      -webkit-backdrop-filter: blur(14px);
      backdrop-filter: blur(14px);
      border-top: 1px solid var(--border-subtle);
    }
  }

  .tab {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 3px;
    min-height: 44px;
    padding: 0;
    background: none;
    border: none;
    color: var(--text-faint);
    font: inherit;
    font-size: 0.6875rem;
    font-weight: var(--fw-medium);
    text-decoration: none;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
  }
  .tab svg {
    width: 23px;
    height: 23px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .tab.on { color: var(--accent); }
  .tab.on svg { fill: color-mix(in srgb, currentColor 18%, transparent); }
  .tab:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: -4px; border-radius: 10px; }

  /* the "Mai mult" sheet */
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .item {
    display: flex;
    align-items: center;
    min-height: 48px;
    padding: 0 14px;
    border-radius: var(--radius-md);
    background: var(--surface-overlay);
    border: 1px solid var(--border-subtle);
    color: var(--text-primary);
    font-weight: var(--fw-medium);
    text-decoration: none;
  }
  .item.on { border-color: var(--accent); color: var(--accent); }
  .item.team { color: var(--accent); }
  /* Arcade is singled out on purpose: most members never find it, so it gets
     the accent like the team pages, in its usual place */
  .item.hl {
    color: var(--accent);
    border-color: color-mix(in srgb, var(--accent) 55%, transparent);
    background: color-mix(in srgb, var(--accent) 10%, var(--surface-overlay));
  }
  .sect {
    margin: var(--space-4) 0 var(--space-2);
    font-family: var(--font-mono);
    font-size: var(--fs-micro);
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: var(--text-faint);
  }
  .foot {
    display: grid;
    margin-top: var(--space-4);
    border-top: 1px solid var(--border-subtle);
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 50px;
    padding: 0 4px;
    background: none;
    border: none;
    border-bottom: 1px solid var(--border-subtle);
    color: var(--text-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .hint { color: var(--text-faint); font-size: var(--fs-micro); }
  .row.out { color: var(--danger); border-bottom: none; }
</style>
