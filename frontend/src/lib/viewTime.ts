/**
 * Time with a page open and in view, reported about once a minute and once
 * more on leaving (the episode and manga chapter pages). It lets Wrapped tell
 * watching or reading from passing through, including for embedded players,
 * which report nothing of their own.
 *
 * Hidden tabs do not count, and one step never adds more than 90s: a laptop
 * that slept with the page open must not wake up to a night of "watching".
 * A report never exceeds 180s, the server's own limit.
 *
 * Returns the cleanup, for an $effect: it sends what is left.
 */
export function trackTimeInView(report: (seconds: number, keepalive: boolean) => void): () => void {
  let pending = 0;
  let since = document.visibilityState === 'visible' ? Date.now() : 0;
  const take = () => {
    if (!since) return;
    const now = Date.now();
    pending += Math.min(90, (now - since) / 1000);
    since = now;
  };
  const flush = (keepalive = false) => {
    take();
    const s = Math.min(180, Math.floor(pending));
    if (s < 1) return;
    pending -= s;
    report(s, keepalive);
  };
  const onVisibility = () => {
    if (document.visibilityState === 'visible') since = Date.now();
    else {
      flush(true);
      since = 0;
    }
  };
  const onPageHide = () => flush(true);
  const tick = setInterval(() => flush(), 60_000);
  document.addEventListener('visibilitychange', onVisibility);
  window.addEventListener('pagehide', onPageHide);
  return () => {
    clearInterval(tick);
    document.removeEventListener('visibilitychange', onVisibility);
    window.removeEventListener('pagehide', onPageHide);
    flush(true);
  };
}
