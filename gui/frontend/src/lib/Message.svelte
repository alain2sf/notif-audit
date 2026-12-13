<script lang="ts">
  import type { Snippet } from "svelte";

  // A centred message in place of the list.
  let { title, children }: { title: string; children?: Snippet } = $props();
</script>

<div class="message" role="status">
  <h2>{title}</h2>
  {@render children?.()}
</div>

<style>
  .message {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 24px 48px 64px;
    text-align: center;
  }
  h2 {
    font-size: 17px;
  }
  .message :global(p) {
    max-width: 46ch;
    color: var(--muted);
  }
</style>
