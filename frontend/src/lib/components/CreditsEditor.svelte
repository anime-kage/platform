<script lang="ts">
  /*
    Admins correct who is credited on a published episode or chapter: the
    translator, the verifier and the publisher. Each can be changed to another
    member or removed. Saving writes all three (PUT /api/admin/releases/{id}/credits).
  */
  import { api } from '$lib/api';
  import { toast } from '$lib/stores/toast';
  import type { AdminUser, ReleaseCredits } from '$shared/types';

  let {
    releaseId,
    credits,
    onSaved
  }: { releaseId: number; credits: ReleaseCredits | null; onSaved: () => void } = $props();

  type Who = { id: number; username: string } | null;
  type Slot = 'translator' | 'verifier' | 'coordinator';
  const SLOTS: { key: Slot; label: string }[] = [
    { key: 'translator', label: 'Tradus de' },
    { key: 'verifier', label: 'Verificat de' },
    { key: 'coordinator', label: 'Publicat de' }
  ];

  let open = $state(false);
  let picks = $state<Record<Slot, Who>>({ translator: null, verifier: null, coordinator: null });
  let query = $state<Record<Slot, string>>({ translator: '', verifier: '', coordinator: '' });
  let results = $state<Record<Slot, AdminUser[]>>({ translator: [], verifier: [], coordinator: [] });
  let saving = $state(false);
  let timers: Partial<Record<Slot, ReturnType<typeof setTimeout>>> = {};

  function start() {
    const pick = (u: { id: number; username: string } | null | undefined): Who => (u ? { id: u.id, username: u.username } : null);
    picks = { translator: pick(credits?.translator), verifier: pick(credits?.verifier), coordinator: pick(credits?.coordinator) };
    query = { translator: '', verifier: '', coordinator: '' };
    results = { translator: [], verifier: [], coordinator: [] };
    open = true;
  }

  function search(slot: Slot) {
    clearTimeout(timers[slot]);
    const q = query[slot].trim();
    if (q.length < 2) {
      results[slot] = [];
      return;
    }
    timers[slot] = setTimeout(async () => {
      try {
        results[slot] = (await api.findUsers(q)).data.slice(0, 6);
      } catch {
        results[slot] = [];
      }
    }, 250);
  }

  function choose(slot: Slot, u: AdminUser) {
    picks[slot] = { id: u.id, username: u.username };
    query[slot] = '';
    results[slot] = [];
  }

  async function save() {
    saving = true;
    try {
      await api.setReleaseCredits(releaseId, {
        translatorId: picks.translator?.id ?? null,
        verifierId: picks.verifier?.id ?? null,
        publisherId: picks.coordinator?.id ?? null
      });
      toast.success('Creditele au fost actualizate.');
      open = false;
      onSaved();
    } catch (e) {
      toast.error((e as { error?: string })?.error ?? 'Nu am putut salva creditele.');
    } finally {
      saving = false;
    }
  }
</script>

{#if !open}
  <button class="ce-open" onclick={start}>Editează creditele</button>
{:else}
  <div class="ce">
    {#each SLOTS as s (s.key)}
      <div class="ce-row">
        <span class="ce-lbl">{s.label}</span>
        <div class="ce-val">
          {#if picks[s.key]}
            <span class="ce-chip">
              {picks[s.key]?.username}
              <button class="ce-x" title="Scoate din credite" aria-label={`Scoate ${picks[s.key]?.username}`} onclick={() => (picks[s.key] = null)}>×</button>
            </span>
          {:else}
            <span class="ce-none">nimeni</span>
          {/if}
          <div class="ce-search">
            <input
              type="search"
              placeholder="Caută alt membru…"
              bind:value={query[s.key]}
              oninput={() => search(s.key)}
              aria-label={`${s.label}: caută un membru`}
            />
            {#if results[s.key].length}
              <ul class="ce-results">
                {#each results[s.key] as u (u.id)}
                  <li><button onclick={() => choose(s.key, u)}>{u.username} <em>{u.role}</em></button></li>
                {/each}
              </ul>
            {/if}
          </div>
        </div>
      </div>
    {/each}
    <div class="ce-actions">
      <button class="btn ghost" onclick={() => (open = false)} disabled={saving}>Renunță</button>
      <button class="btn fill" onclick={save} disabled={saving}>{saving ? 'Se salvează…' : 'Salvează creditele'}</button>
    </div>
  </div>
{/if}

<style>
  .ce-open {
    background: none; border: 0; padding: 0; margin-top: var(--space-2); cursor: pointer;
    font-family: var(--font-mono); font-size: var(--fs-micro); color: var(--text-muted); text-decoration: underline;
  }
  .ce-open:hover { color: var(--accent); }
  .ce {
    margin-top: var(--space-3); padding: var(--space-3); border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg); background: var(--surface-raised); display: flex; flex-direction: column; gap: var(--space-3);
  }
  .ce-row { display: grid; grid-template-columns: 7.5rem minmax(0, 1fr); gap: var(--space-2); align-items: start; }
  .ce-lbl { font-family: var(--font-mono); font-size: var(--fs-micro); text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-muted); padding-top: 6px; }
  .ce-val { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: flex-start; min-width: 0; }
  .ce-chip {
    display: inline-flex; align-items: center; gap: 6px; padding: 4px 6px 4px 10px; border-radius: var(--radius-pill);
    background: var(--surface-inset); border: 1px solid var(--border-default); font-size: var(--fs-small);
  }
  .ce-x { background: none; border: 0; color: var(--text-muted); cursor: pointer; font-size: 16px; line-height: 1; padding: 0 2px; }
  .ce-x:hover { color: var(--danger); }
  .ce-none { font-size: var(--fs-small); color: var(--text-faint); padding-top: 5px; }
  .ce-search { position: relative; flex: 1 1 180px; min-width: 0; }
  .ce-search input {
    width: 100%; background: var(--surface-inset); border: 1px solid var(--border-subtle); border-radius: 8px;
    padding: 6px 10px; color: var(--text-primary); font: inherit; font-size: var(--fs-small);
  }
  .ce-results {
    position: absolute; z-index: 5; left: 0; right: 0; top: calc(100% + 4px); list-style: none; margin: 0; padding: 4px;
    background: var(--surface-overlay); border: 1px solid var(--border-default); border-radius: 8px; box-shadow: var(--shadow-2);
  }
  .ce-results button {
    width: 100%; text-align: left; background: none; border: 0; padding: 6px 8px; border-radius: 6px;
    color: var(--text-primary); font: inherit; font-size: var(--fs-small); cursor: pointer;
  }
  .ce-results button:hover { background: var(--surface-inset); }
  .ce-results em { font-style: normal; color: var(--text-faint); font-size: var(--fs-micro); margin-left: 6px; }
  .ce-actions { display: flex; justify-content: flex-end; gap: var(--space-2); }
  @media (max-width: 560px) { .ce-row { grid-template-columns: 1fr; } }
  /* .btn is not global (see CLAUDE.md) */
  .btn { padding: 7px 14px; border-radius: 8px; font: inherit; font-size: var(--fs-small); cursor: pointer; border: 1px solid transparent; }
  .btn.fill { background: var(--accent); color: var(--on-accent); }
  .btn.ghost { background: none; border-color: var(--border-default); color: var(--text-muted); }
  .btn:disabled { opacity: 0.5; cursor: default; }
  .ce-open:focus-visible, .ce-x:focus-visible, .btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
</style>
