<script lang="ts">
  import { onMount } from "svelte";
  import { loadIcons, message, onFind, onRescan, openPrivacySettings, scan as runScan, type Icons, type Scan } from "./lib/api";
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

  const items = $derived(search(scan?.items.filter(filter.matches) ?? [], text));
  const item = $derived(items.find((i) => i.key === selected));

  async function rescan() {
    if (scanning) return;
    scanning = true;
    error = "";
    try {
      const next = await runScan();
      scan = next;
      icons = {};
      selected = undefined; // the keys belong to one scan
      // The list is useful without icons, so it does not wait for them, and a
      // failure only means that letters are shown.
      loadIcons(next.id).then(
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

  onMount(() => {
    const stop = [onRescan(rescan), onFind(() => searchField?.select())];
    rescan();
    return () => stop.forEach((s) => s());
  });
</script>

<div class="window" class:detail={item}>
  <Sidebar {scan} bind:filter />

  <main>
    <header class="drag">
      <div>
        <h1>{filter.label}</h1>
        {#if scan?.copies}<span class="copies">Test copies, not your live data</span>{/if}
      </div>
      <input type="search" placeholder="Search" aria-label="Search entries" bind:this={searchField} bind:value={text} />
      <button class="button" disabled={scanning} onclick={rescan}>{scanning ? "Scanning…" : "Rescan"}</button>
    </header>

    {#each scan?.warnings ?? [] as warning (warning)}<p class="warning selectable">{warning}</p>{/each}

    {#if error}
      <Message title="The scan failed"><p class="selectable">{error}</p></Message>
    {:else if !scan}
      <Message title="Looking for leftovers…"><p>This takes a few seconds.</p></Message>
    {:else if scan.needsAccess}
      <Message title="Full Disk Access is needed">
        <p>macOS protects the notification database. Allow Notif Audit under Privacy &amp; Security → Full Disk Access, then quit and reopen it.</p>
        <button class="button primary" onclick={() => openPrivacySettings()}>Open System Settings</button>
      </Message>
    {:else if items.length > 0}
      <ItemList {items} {icons} bind:selected />
    {:else if text}
      <Message title="No match"><p>Nothing here matches “{text}”.</p></Message>
    {:else if filter.id === "attention"}
      <Message title="Nothing needs attention">
        <p>All {scan.items.length} entries belong to apps that exist, or to macOS.</p>
      </Message>
    {:else}
      <Message title="No entries" />
    {/if}

    {#if scan && !scan.needsAccess}
      <footer>
        {scan.preferences.error ? "Preferences could not be read" : `${scan.preferences.count} preferences entries`}
        · {scan.database.error ? "Database could not be read" : `${scan.database.count} database apps`}
        · System Settings may already hide missing apps
      </footer>
    {/if}
  </main>

  {#if item}<Detail {item} icon={icons[item.key]} />{/if}
</div>

<style>
  .window {
    display: grid;
    grid-template-columns: 220px minmax(0, 1fr);
    height: 100%;
  }
  .window.detail {
    grid-template-columns: 220px minmax(0, 1fr) 320px;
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
    white-space: nowrap;
  }
  .copies {
    font-size: 11px;
    font-weight: 600;
    color: var(--amber);
  }
  input {
    width: 180px;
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
</style>
