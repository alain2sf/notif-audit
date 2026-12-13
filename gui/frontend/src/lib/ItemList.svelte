<script lang="ts">
  import AppIcon from "./AppIcon.svelte";
  import type { Icons, Item } from "./api";
  import Pill from "./Pill.svelte";

  let { items, icons, selected = $bindable() }: { items: Item[]; icons: Icons; selected?: string } = $props();

  let list: HTMLUListElement;

  // The second line says what is gone, or the bundle id. If the id is already
  // the name, because nothing else is known, it says where the entry is.
  function subtitle(item: Item): { text: string; mono: boolean } {
    if (item.gone.length > 0) return { text: `Gone: ${item.gone.join(", ")}`, mono: true };
    if (item.bundleId !== item.name) return { text: item.bundleId, mono: true };
    return { text: item.stores.join(" · "), mono: false };
  }

  // One row is in the tab order; the arrow keys move between rows.
  const current = $derived(items.some((i) => i.key === selected) ? selected : items[0]?.key);

  function onkeydown(event: KeyboardEvent) {
    const steps: Record<string, number> = { ArrowDown: 1, ArrowUp: -1, Home: -Infinity, End: Infinity };
    const step = steps[event.key];
    if (step === undefined) return;
    event.preventDefault();
    const from = items.findIndex((i) => i.key === current);
    const to = Math.min(items.length - 1, Math.max(0, from + step));
    selected = items[to]?.key;
    list.querySelectorAll<HTMLElement>("[role=option]")[to]?.focus();
  }
</script>

<ul bind:this={list} role="listbox" aria-label="Entries">
  {#each items as item (item.key)}
    {@const second = subtitle(item)}
    <li
      role="option"
      aria-selected={item.key === selected}
      tabindex={item.key === current ? 0 : -1}
      class:quiet={!item.attention}
      onclick={() => (selected = item.key)}
      onfocus={() => (selected = item.key)}
      {onkeydown}
    >
      <AppIcon name={item.name} icon={icons[item.key]} />
      <div class="names">
        <div class="name">{item.name}</div>
        <div class="second" class:mono={second.mono}>{second.text}</div>
      </div>
      <Pill status={item.status} label={item.label} />
    </li>
  {/each}
</ul>

<style>
  ul {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 4px 10px 12px;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 10px;
    border-radius: 8px;
  }
  li:hover {
    background: var(--hover);
  }
  li[aria-selected="true"] {
    background: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  li:focus-visible {
    outline-offset: -3px;
  }
  .names {
    flex: 1;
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
