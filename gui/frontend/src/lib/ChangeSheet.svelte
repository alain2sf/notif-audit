<script lang="ts" module>
  import type { Outcome, Removal, Review, Step } from "./api";

  /** What the sheet shows: a question, or a change that runs or has ended. */
  export type Change =
    | { kind: "remove"; review: Review; phase: Phase }
    | { kind: "undo"; removal: Removal; phase: Phase };

  type Phase = "ask" | "running" | { outcome: Outcome };
</script>

<script lang="ts">
  import { showBackups } from "./api";

  interface Props {
    change: Change;
    steps: Step[];
    stillBusy: boolean; // the user tried to quit meanwhile
    onconfirm: () => void;
    onclose: () => void;
    onundo: () => void;
  }
  let { change, steps, stillBusy, onconfirm, onclose, onundo }: Props = $props();

  let dialog: HTMLDialogElement;
  $effect(() => dialog.showModal());

  const outcome = $derived(typeof change.phase === "object" ? change.phase.outcome : undefined);
  const restarts = $derived(change.kind === "remove" ? change.review.restarts : change.removal.restarts);
  const remove = $derived(change.kind === "remove");
  const title = $derived.by(() => {
    if (change.phase === "ask") return remove ? "Review changes" : "Undo the last removal?";
    if (change.phase === "running") return remove ? "Removing…" : "Putting back…";
    if (outcome?.command) return "Something needs your help";
    if (outcome?.error) return "Nothing was changed";
    return remove ? "Removed" : "The removal is undone";
  });
</script>

<dialog
  bind:this={dialog}
  aria-labelledby="sheet-title"
  oncancel={(event) => {
    // Escape closes the sheet, but never during a change.
    event.preventDefault();
    if (change.phase !== "running") onclose();
  }}
>
  <h2 id="sheet-title">{title}</h2>

  {#if change.phase === "ask"}
    {#if change.kind === "remove"}
      <ul class="items">
        {#each change.review.items as item, i (i)}
          <li>
            <strong>{item.name}</strong>
            {#if item.bundleId !== item.name}<span class="mono">{item.bundleId}</span>{/if}
            <p>
              {item.deletes.join(", ")}{#if item.gone.length > 0}: <span class="mono">{item.gone.join(", ")}</span>. The entry is kept{/if}
            </p>
          </li>
        {/each}
      </ul>
      <p><strong>In total:</strong> {change.review.total.join(", ")}</p>
      <p class="note">
        Both stores are backed up first, with the text of stored notifications, in
        <span class="mono">{change.review.backups}</span>
      </p>
    {:else}
      <p class="note">
        Removed on {change.removal.when}.
        {#if change.removal.interrupted}It was interrupted: only what it did remove is put back.{/if}
        Everything that changed since is kept.
      </p>
      <ul class="items">
        {#each change.removal.parts as part, i (i)}<li>{part}</li>{/each}
      </ul>
    {/if}
    {#if restarts}<p class="note">The notification services are restarted afterwards. Banners on screen can disappear.</p>{/if}
    <footer>
      <button class="button" onclick={onclose}>Cancel</button>
      <button class="button primary" onclick={onconfirm}>{remove ? "Remove" : "Put back"}</button>
    </footer>
  {:else}
    <ul class="steps" aria-live="polite">
      {#each steps as step, i (i)}
        <li class:warning={step.id === "warning"}>
          <span aria-hidden="true">{step.id === "warning" ? "!" : outcome || i < steps.length - 1 ? "✓" : "…"}</span>
          {step.text}
        </li>
      {/each}
    </ul>
    {#if change.phase === "running" && stillBusy}
      <p class="box warn">Please wait: the app can quit when this is finished.</p>
    {/if}
    {#if outcome}
      {#if outcome.command}
        <p class="box bad selectable">{outcome.error}</p>
        <p>To restore the preferences, run this in Terminal:</p>
        <p class="box selectable mono">{outcome.command}</p>
      {:else if outcome.error}
        <p class="box warn selectable">{outcome.error}</p>
      {:else if outcome.checkError}
        <p class="box warn selectable">
          The change is complete, but the result could not be checked: {outcome.checkError}. Log out and in, then rescan.
        </p>
      {/if}
      {#if outcome.notes.length > 0}
        <ul class="box warn">
          {#each outcome.notes as note, i (i)}<li class="selectable">{note}</li>{/each}
        </ul>
      {/if}
      <footer>
        {#if outcome.backup}<button class="button" onclick={() => showBackups()}>Show backup</button>{/if}
        {#if remove && !outcome.error}<button class="button" onclick={onundo}>Undo…</button>{/if}
        <button class="button primary" onclick={onclose}>Done</button>
      </footer>
    {/if}
  {/if}
</dialog>

<style>
  dialog {
    flex-direction: column;
    gap: 12px;
    width: min(560px, 90vw);
    max-height: 84vh;
    padding: 22px 24px;
    border: 1px solid var(--line);
    border-radius: 14px;
    color: var(--text);
    background: var(--pane);
    box-shadow: 0 20px 60px rgb(0 0 0 / 0.35);
    overflow-wrap: anywhere;
  }
  dialog[open] {
    display: flex;
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.3);
  }
  h2 {
    font-size: 17px;
  }
  ul {
    list-style: none;
  }
  .items {
    flex: 0 1 auto;
    min-height: 60px;
    overflow-y: auto;
    border: 1px solid var(--line);
    border-radius: 9px;
  }
  .items li {
    padding: 8px 12px;
  }
  .items li + li {
    border-top: 1px solid var(--line);
  }
  .items p,
  .note {
    font-size: 12px;
    color: var(--muted);
  }
  .mono {
    font: 11px/1.45 var(--mono);
  }
  .steps li {
    display: grid;
    grid-template-columns: 22px 1fr;
    padding: 4px 0;
  }
  .steps span {
    font-weight: 700;
    color: var(--green);
  }
  .steps .warning span {
    color: var(--amber);
  }
  .box {
    padding: 10px 12px;
    border-radius: 9px;
    background: var(--panel);
  }
  .warn {
    color: var(--amber);
    background: var(--amber-bg);
  }
  .bad {
    color: var(--red);
    background: var(--red-bg);
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    margin-top: 6px;
  }
</style>
