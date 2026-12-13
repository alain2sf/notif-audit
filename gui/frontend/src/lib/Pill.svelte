<script lang="ts">
  let { status, label }: { status: string; label: string } = $props();
</script>

<span class="pill {status}">{label}</span>

<style>
  .pill {
    padding: 2px 9px;
    border-radius: 99px;
    font-size: 11px;
    font-weight: 500;
    white-space: nowrap;
    color: var(--muted);
    background: var(--grey-bg);
  }
  .missing,
  .broken {
    color: var(--red);
    background: var(--red-bg);
  }
  .stale-source {
    color: var(--stale);
    background: var(--stale-bg);
  }
  .ok {
    color: var(--green);
    background: var(--green-bg);
  }
  .system {
    color: var(--orange);
    background: var(--orange-bg);
  }
  .helper {
    color: var(--cyan);
    background: var(--cyan-bg);
  }
  .iphone {
    color: var(--violet);
    background: var(--violet-bg);
  }
  .moved {
    color: var(--blue);
    background: var(--blue-bg);
  }
</style>
