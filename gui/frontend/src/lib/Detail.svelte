<script lang="ts">
  import AppIcon from "./AppIcon.svelte";
  import type { Item } from "./api";
  import Pill from "./Pill.svelte";
  import Splitter from "./Splitter.svelte";

  let { item, icon, width = $bindable() }: { item: Item; icon?: string; width: number } = $props();

  const marks: Record<string, [string, string]> = {
    present: ["✓", "found"],
    missing: ["✕", "not found"],
    unknown: ["?", "unknown"],
    skipped: ["–", "not needed"],
  };
</script>

<aside aria-label="Details">
  <Splitter bind:width />
  <div class="content">
  <header>
    <AppIcon name={item.name} {icon} large />
    <div>
      <h2 class="selectable">{item.name}</h2>
      <Pill status={item.status} label={item.label} />
    </div>
  </header>
  {#if item.bundleId !== item.name}<p class="id selectable">{item.bundleId}</p>{/if}
  <p class="selectable">{item.reason}</p>

  <h3>Stored in</h3>
  <ul>
    {#each item.stores as store (store)}<li>{store}</li>{/each}
  </ul>

  {#if item.checks.length > 0}
    <h3>Checks</h3>
    <dl>
      {#each item.checks as check, i (i)}
        {@const [mark, words] = marks[check.state] ?? ["?", "unknown"]}
        <div class="check {check.state}">
          <span class="mark" role="img" aria-label={words}>{mark}</span>
          <dt>{check.name}</dt>
          <dd class="selectable" class:path={check.detail.startsWith("/")}>{check.detail}</dd>
        </div>
      {/each}
    </dl>
  {/if}

  <h3>Removing it</h3>
  {#if item.deletes.length > 0}
    <p>Deletes:</p>
    <ul class="bullets">
      {#each item.deletes as part (part)}<li>{part}</li>{/each}
    </ul>
    {#if item.gone.length > 0}<p>The entry itself is kept.</p>{/if}
  {:else}
    <p>Nothing to remove here.</p>
  {/if}
  </div>
</aside>

<style>
  aside {
    position: relative;
    min-width: 0;
    min-height: 0;
    border-left: 1px solid var(--line);
    background: var(--panel);
  }
  .content {
    height: 100%;
    overflow-y: auto;
    padding: 64px 20px 20px;
    overflow-wrap: anywhere;
  }
  header {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: 12px;
  }
  h2 {
    margin-bottom: 4px;
    font-size: 17px;
    line-height: 1.25;
  }
  h3 {
    margin: 20px 0 6px;
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  ul {
    list-style: none;
  }
  .bullets {
    margin: 4px 0;
    padding-left: 18px;
    list-style: disc;
  }
  .id {
    margin-bottom: 10px;
    font: 11px/1.4 var(--mono);
    color: var(--muted);
  }
  .check {
    display: grid;
    grid-template-columns: 20px 1fr;
    padding: 5px 0;
  }
  .mark {
    font-weight: 700;
    color: var(--muted);
  }
  .missing .mark {
    color: var(--red);
  }
  .present .mark {
    color: var(--green);
  }
  dt {
    font-weight: 500;
  }
  dd {
    grid-column: 2;
    color: var(--muted);
  }
  .path {
    font: 11px/1.45 var(--mono);
  }
</style>
