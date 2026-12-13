<script lang="ts">
  import type { Scan } from "./api";
  import { problems, views, type Filter } from "./filters";

  let {
    scan,
    filter = $bindable(),
    onsettings,
    onundo,
  }: { scan?: Scan; filter: Filter; onsettings: () => void; onundo?: () => void } = $props();

  const count = (f: Filter) => scan?.items.filter(f.matches).length ?? 0;
</script>

{#snippet row(f: Filter)}
  <li>
    <button class:current={filter.id === f.id} aria-current={filter.id === f.id} onclick={() => (filter = f)}>
      <span>{f.label}</span>
      <span class="count">{count(f)}</span>
    </button>
  </li>
{/snippet}

<nav class="drag" aria-label="Filters">
  <ul>
    {#each views as f (f.id)}{@render row(f)}{/each}
  </ul>
  {#if problems.some((f) => count(f) > 0)}
    <h2>Problems</h2>
    <ul>
      {#each problems.filter((f) => count(f) > 0) as f (f.id)}{@render row(f)}{/each}
    </ul>
  {/if}

  <button class="settings" onclick={onsettings}>Notification Settings…</button>
  {#if onundo}<button class="undo" onclick={onundo}><span aria-hidden="true">↩</span> Undo last removal…</button>{/if}
  {#if scan}
    {@const verified = scan.readOnly.length === 0}
    <section class="card" class:verified aria-label="Safety status">
      {#if verified}
        <h3>✓ Formats verified</h3>
        <p>macOS {scan.build}</p>
      {:else}
        <h3>⚠ Read-only</h3>
        {#each scan.readOnly as reason (reason)}<p class="selectable">{reason}</p>{/each}
      {/if}
    </section>
  {/if}
</nav>

<style>
  nav {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-height: 0;
    padding: 56px 12px 12px;
  }
  ul {
    list-style: none;
  }
  h2 {
    margin: 14px 10px 2px;
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  button {
    display: flex;
    justify-content: space-between;
    width: 100%;
    padding: 6px 10px;
    border-radius: 7px;
    text-align: left;
  }
  button:hover {
    background: var(--hover);
  }
  button.current {
    background: var(--accent);
    color: var(--on-accent);
  }
  .count {
    font-variant-numeric: tabular-nums;
    opacity: 0.75;
  }
  .settings,
  .undo {
    justify-content: center;
    gap: 6px;
  }
  .settings {
    margin-top: auto;
    background: var(--grey-bg);
  }
  .undo {
    border: 1px solid color-mix(in srgb, var(--accent) 45%, transparent);
    font-weight: 600;
    color: var(--accent-text);
    background: color-mix(in srgb, var(--accent) 14%, transparent);
  }
  .undo:hover {
    background: color-mix(in srgb, var(--accent) 24%, transparent);
  }
  .card {
    margin-top: 4px;
    max-height: 45%;
    overflow-y: auto;
    padding: 10px 12px;
    border-radius: 10px;
    color: var(--amber);
    background: var(--amber-bg);
    overflow-wrap: anywhere;
  }
  .card.verified {
    color: var(--green);
    background: var(--green-bg);
  }
  h3 {
    font-size: 13px;
  }
  p {
    font-size: 12px;
  }
</style>
