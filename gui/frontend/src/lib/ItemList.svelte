<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import AppIcon from "./AppIcon.svelte";
  import type { Icons, Item } from "./api";
  import Pill from "./Pill.svelte";

  interface Props {
    items: Item[];
    icons: Icons;
    selected?: string;
    staged: SvelteSet<string>;
    readOnly: boolean;
  }
  let { items, icons, selected = $bindable(), staged, readOnly }: Props = $props();

  let grid: HTMLDivElement;

  const canStage = (item: Item) => !readOnly && item.deletes.length > 0;
  const choices = $derived(items.filter(canStage));
  const chosen = $derived(choices.filter((i) => staged.has(i.key)).length);

  function toggle(item: Item) {
    if (!canStage(item)) return;
    if (!staged.delete(item.key)) staged.add(item.key);
  }

  function toggleAll() {
    const all = chosen === choices.length;
    for (const item of choices) all ? staged.delete(item.key) : staged.add(item.key);
  }

  // The second line says what is gone, or the bundle id. If the id is already
  // the name, because nothing else is known, it says where the entry is.
  function subtitle(item: Item): { text: string; mono: boolean } {
    if (item.gone.length > 0) return { text: `Gone: ${item.gone.join(", ")}`, mono: true };
    if (item.bundleId !== item.name) return { text: item.bundleId, mono: true };
    return { text: item.stores.join(" · "), mono: false };
  }

  // One row is in the tab order; the arrow keys move between rows.
  const current = $derived(items.some((i) => i.key === selected) ? selected : items[0]?.key);

  function onkeydown(event: KeyboardEvent, item: Item) {
    if (event.key === " ") {
      event.preventDefault();
      toggle(item);
      return;
    }
    const steps: Record<string, number> = { ArrowDown: 1, ArrowUp: -1, Home: -Infinity, End: Infinity };
    const step = steps[event.key];
    if (step === undefined) return;
    event.preventDefault();
    const from = items.findIndex((i) => i.key === current);
    const to = Math.min(items.length - 1, Math.max(0, from + step));
    selected = items[to]?.key;
    grid.querySelectorAll<HTMLElement>("[data-row]")[to]?.focus();
  }
</script>

{#if choices.length > 1}
  <label class="all">
    <input
      type="checkbox"
      checked={chosen === choices.length}
      indeterminate={chosen > 0 && chosen < choices.length}
      onchange={toggleAll}
    />
    Select all {choices.length}
  </label>
{/if}

<div class="grid" bind:this={grid} role="grid" aria-label="Entries">
  {#each items as item (item.key)}
    {@const second = subtitle(item)}
    <div
      class="row"
      data-row
      role="row"
      aria-selected={item.key === selected}
      tabindex={item.key === current ? 0 : -1}
      class:quiet={!item.attention}
      onclick={() => (selected = item.key)}
      onfocus={() => (selected = item.key)}
      onkeydown={(e) => onkeydown(e, item)}
    >
      <div class="box" role="gridcell">
        {#if canStage(item)}
          <input
            type="checkbox"
            tabindex="-1"
            aria-label="Remove {item.name}"
            checked={staged.has(item.key)}
            onclick={(e) => e.stopPropagation()}
            onchange={() => toggle(item)}
          />
        {/if}
      </div>
      <div class="cell" role="gridcell">
        <AppIcon name={item.name} icon={icons[item.key]} />
        <div class="names">
          <div class="name">{item.name}</div>
          <div class="second" class:mono={second.mono}>{second.text}</div>
        </div>
      </div>
      <div role="gridcell"><Pill status={item.status} label={item.label} /></div>
    </div>
  {/each}
</div>

<style>
  .all {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 2px 20px 6px;
    font-size: 12px;
    color: var(--muted);
  }
  input {
    margin: 0;
    accent-color: var(--accent);
  }
  .grid {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 2px 10px 12px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 10px;
    border-radius: 8px;
  }
  .row:hover {
    background: var(--hover);
  }
  .row[aria-selected="true"] {
    background: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  .row:focus-visible {
    outline-offset: -3px;
  }
  .box {
    display: grid;
    width: 14px;
  }
  .cell {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .names {
    min-width: 0;
  }
  .name,
  .second {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name {
    font-weight: 500;
  }
  .quiet .name {
    font-weight: 400;
  }
  .second {
    font-size: 11px;
    color: var(--muted);
  }
  .mono {
    font-family: var(--mono);
  }
</style>
