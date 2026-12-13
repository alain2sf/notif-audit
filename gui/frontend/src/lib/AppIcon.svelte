<script lang="ts">
  // The icon of an application that exists, or the first letter of its name.
  let { name, icon, large = false }: { name: string; icon?: string; large?: boolean } = $props();
  // A name like com.example.editor is a bundle id: its last part says most.
  const word = $derived(/^\S+\.\S+$/.test(name) ? name.slice(name.lastIndexOf(".") + 1) : name);
  const letter = $derived(word.match(/[\p{L}\p{N}]/u)?.[0]?.toUpperCase() ?? "?");
</script>

{#if icon}
  <img class:large src={icon} alt="" draggable="false" />
{:else}
  <span class:large aria-hidden="true">{letter}</span>
{/if}

<style>
  img,
  span {
    flex: none;
    width: 28px;
    height: 28px;
  }
  span {
    display: grid;
    place-items: center;
    border: 1px dashed var(--muted);
    border-radius: 7px;
    font-weight: 600;
    color: var(--muted);
  }
  .large {
    width: 52px;
    height: 52px;
    font-size: 22px;
  }
  span.large {
    border-radius: 12px;
  }
</style>
