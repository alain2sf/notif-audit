<script lang="ts">
  import { onMount } from "svelte";
  import { SvelteSet } from "svelte/reactivity";
  import * as api from "./lib/api";
  import { message, type Icons, type Scan, type Step } from "./lib/api";
  import ChangeSheet, { type Change } from "./lib/ChangeSheet.svelte";
  import Detail from "./lib/Detail.svelte";
  import { search, views, type Filter } from "./lib/filters";
  import ItemList from "./lib/ItemList.svelte";
  import Message from "./lib/Message.svelte";
  import Sidebar from "./lib/Sidebar.svelte";

  let scan = $state.raw<Scan>();
  let icons = $state.raw<Icons>({});
  let scanning = $state(false);
  let error = $state("");
  let filter = $state.raw<Filter>(views[0]!);
  let text = $state("");
  let selected = $state<string>();
  let searchField = $state<HTMLInputElement>();

  const staged = new SvelteSet<string>(); // keys of the items to remove
  let change = $state.raw<Change>();
  let steps = $state.raw<Step[]>([]);
  let stillBusy = $state(false);
  let canUndo = $state(false);
  let problem = $state(""); // why a review or an undo could not start

  // The width of the detail pane is remembered on this Mac.
  const widthKey = "detail-width";
  let detailWidth = $state(Number(localStorage.getItem(widthKey)) || 320);
  $effect(() => localStorage.setItem(widthKey, String(detailWidth)));

  const readOnly = $derived((scan?.readOnly.length ?? 0) > 0);
  const items = $derived(search(scan?.items.filter(filter.matches) ?? [], text));
  const item = $derived(items.find((i) => i.key === selected));

  async function rescan() {
    if (scanning || change) return;
    scanning = true;
    error = "";
    problem = "";
    try {
      const next = await api.scan();
      scan = next;
      icons = {};
      // The keys belong to one scan.
      selected = undefined;
      staged.clear();
      canUndo = (await api.lastRemoval().catch(() => undefined)) !== undefined;
      // The list is useful without icons, so it does not wait for them, and a
      // failure only means that letters are shown.
      api.loadIcons(next.id).then(
        (loaded) => {
          if (scan === next) icons = loaded;
        },
        () => {},
      );
    } catch (e) {
      error = message(e);
    } finally {
      scanning = false;
    }
  }

  async function startReview() {
    if (!scan || scanning || change || staged.size === 0) return;
    problem = "";
    try {
      change = { kind: "remove", review: await api.review(scan.id, [...staged]), phase: "ask" };
    } catch (e) {
      problem = message(e);
    }
  }

  async function startUndo() {
    if (scanning || (change && typeof change.phase !== "object")) return;
    problem = "";
    try {
      const removal = await api.lastRemoval();
      change = removal && { kind: "undo", removal, phase: "ask" };
      if (!removal) problem = "There is no removal to undo.";
    } catch (e) {
      change = undefined;
      problem = message(e);
    }
  }

  async function openSettings() {
    problem = "";
    try {
      await api.openNotificationSettings();
    } catch (e) {
      problem = message(e);
    }
  }

  async function confirm() {
    if (change?.phase !== "ask") return;
    const asked = change;
    steps = [];
    stillBusy = false;
    change = { ...asked, phase: "running" };
    try {
      const outcome = asked.kind === "remove" ? await api.apply(asked.review.id) : await api.undo(asked.removal.id);
      change = { ...asked, phase: { outcome } };
    } catch (e) {
      // Refused before it began.
      change = undefined;
      problem = message(e);
    }
  }

  function closeSheet() {
    const changed = typeof change?.phase === "object";
    change = undefined;
    if (changed) rescan(); // the list is old after a change, or after a failed one
  }

  onMount(() => {
    const stop = [
      api.onRescan(rescan),
      api.onFind(() => searchField?.select()),
      api.onReview(startReview),
      api.onUndo(startUndo),
      api.onSettings(openSettings),
      api.onStep((step) => (steps = [...steps, step])),
      api.onStillBusy(() => (stillBusy = true)),
    ];
    rescan();
    return () => stop.forEach((s) => s());
  });
</script>

<div class="window" class:detail={item} style:--detail="{detailWidth}px">
  <Sidebar {scan} bind:filter onsettings={openSettings} onundo={canUndo ? startUndo : undefined} />

  <main>
    <header class="drag">
      <div>
        <h1>{filter.label}</h1>
        {#if scan?.copies}<span class="copies">Test copies, not live data</span>{/if}
      </div>
      <input type="search" placeholder="Search" aria-label="Search entries" bind:this={searchField} bind:value={text} />
      <button class="button" disabled={scanning} onclick={rescan}>{scanning ? "Scanning…" : "Rescan"}</button>
    </header>

    {#each scan?.warnings ?? [] as warning (warning)}<p class="warning selectable">{warning}</p>{/each}

    {#if problem}<p class="warning selectable" role="alert">{problem}</p>{/if}

    {#if error}
      <Message title="The scan failed"><p class="selectable">{error}</p></Message>
    {:else if !scan}
      <Message title="Looking for leftovers…"><p>This takes a few seconds.</p></Message>
    {:else if scan.needsAccess}
      <Message title="Full Disk Access is needed">
        <p>macOS protects the notification database. Allow Notif Audit under Privacy &amp; Security → Full Disk Access, then quit and reopen it.</p>
        <button class="button primary" onclick={() => api.openPrivacySettings()}>Open System Settings</button>
      </Message>
    {:else if items.length > 0}
      <ItemList {items} {icons} {staged} {readOnly} bind:selected />
    {:else if text}
      <Message title="No match"><p>Nothing here matches “{text}”.</p></Message>
    {:else if filter.id === "attention"}
      <Message title="Nothing needs attention">
        <p>All {scan.items.length} entries belong to apps on this Mac or your iPhone, or to macOS.</p>
      </Message>
    {:else}
      <Message title="No entries" />
    {/if}

    {#if staged.size > 0}
      <footer class="staged">
        <strong>{staged.size} {staged.size === 1 ? "change" : "changes"} staged</strong>
        <button class="button" onclick={() => staged.clear()}>Clear</button>
        <button class="button primary" onclick={startReview}>Review changes</button>
      </footer>
    {:else if scan && !scan.needsAccess}
      <footer>
        {scan.preferences.error ? "Preferences could not be read" : `${scan.preferences.count} preferences entries`}
        · {scan.database.error ? "Database could not be read" : `${scan.database.count} database apps`}
        · System Settings may already hide missing apps
      </footer>
    {/if}
  </main>

  {#if item}<Detail {item} icon={icons[item.key]} bind:width={detailWidth} />{/if}
</div>

{#if change}
  <ChangeSheet {change} {steps} {stillBusy} onconfirm={confirm} onclose={closeSheet} onundo={startUndo} />
{/if}

<style>
  .window {
    display: grid;
    grid-template-columns: 220px minmax(0, 1fr);
    height: 100%;
  }
  .window.detail {
    grid-template-columns: 220px minmax(0, 1fr) var(--detail);
  }
  main {
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-left: 1px solid var(--line);
    background: var(--pane);
  }
  header {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 20px 10px;
  }
  header div {
    flex: 1;
    min-width: 0;
  }
  h1 {
    font-size: 17px;
  }
  h1,
  .copies {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .copies {
    display: block;
    font-size: 11px;
    font-weight: 600;
    color: var(--amber);
  }
  input {
    flex: 0 1 180px;
    min-width: 90px;
    padding: 5px 10px;
    border: 1px solid var(--line);
    border-radius: 7px;
    background: var(--panel);
    user-select: text;
    -webkit-user-select: text;
  }
  .warning {
    margin: 0 20px 8px;
    padding: 8px 12px;
    border-radius: 8px;
    color: var(--amber);
    background: var(--amber-bg);
  }
  footer {
    padding: 8px 20px;
    border-top: 1px solid var(--line);
    font-size: 11px;
    color: var(--muted);
  }
  .staged {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 20px;
    font-size: 13px;
    color: var(--text);
  }
  .staged strong {
    flex: 1;
  }
</style>
