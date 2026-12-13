<script lang="ts">
  // The left edge of the detail pane. Drag it, or focus it and use the arrow
  // keys. A double click restores the usual width.
  let { width = $bindable() }: { width: number } = $props();

  const min = 260;
  const usual = 320;
  const middle = 380; // the list keeps at least this
  const sidebar = 220;

  let dragging = $state(false);
  let windowWidth = $state(window.innerWidth);
  const max = $derived(Math.max(min, windowWidth - sidebar - middle));

  const set = (value: number) => (width = Math.round(Math.min(max, Math.max(min, value))));

  // A smaller window makes the pane smaller too.
  $effect(() => {
    if (width > max) set(max);
  });

  function onkeydown(event: KeyboardEvent) {
    const step = { ArrowLeft: 20, ArrowRight: -20 }[event.key];
    if (step === undefined) return;
    event.preventDefault();
    set(width + step);
  }
</script>

<svelte:window bind:innerWidth={windowWidth} />

<!-- A separator that can be focused and moved is a control by the ARIA rules. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class:dragging
  role="separator"
  tabindex="0"
  aria-orientation="vertical"
  aria-label="Width of the details"
  aria-valuenow={width}
  aria-valuemin={min}
  aria-valuemax={max}
  onpointerdown={(e) => {
    e.currentTarget.setPointerCapture(e.pointerId);
    dragging = true;
  }}
  onpointermove={(e) => dragging && set(windowWidth - e.clientX)}
  onpointerup={() => (dragging = false)}
  onpointercancel={() => (dragging = false)}
  ondblclick={() => set(usual)}
  {onkeydown}
></div>

<style>
  div {
    position: absolute;
    z-index: 1;
    top: 0;
    bottom: 0;
    left: -4px;
    width: 8px;
    cursor: col-resize;
    touch-action: none;
  }
  div::after {
    content: "";
    position: absolute;
    inset: 0 3px;
    transition: background 0.12s;
  }
  div:hover::after,
  .dragging::after {
    background: var(--accent);
  }
</style>
