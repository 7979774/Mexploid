<script lang="ts">
  import type { Snippet } from 'svelte';

  let {
    title,
    width = 640,
    onclose,
    children,
    header,
    actions,
  }: { title: string; width?: number; onclose: () => void; children: Snippet; header?: Snippet; actions?: Snippet } = $props();

  $effect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onclose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<div class="overlay" role="presentation" onclick={onclose}></div>
<div class="dialog" role="dialog" aria-modal="true" aria-label={title} style:width="min({width}px, calc(100vw - 32px))">
  <h2>{title}</h2>
  <!-- タイトルの下の、スクロールしない欄(タブなど)。 -->
  {#if header}<div class="header">{@render header()}</div>{/if}
  <div class="body">{@render children()}</div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</div>

<style>
  .overlay { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.62); z-index: 60; }
  .dialog {
    position: fixed;
    z-index: 61;
    left: 50%;
    top: 50%;
    transform: translate(-50%, -50%);
    max-height: calc(100vh - 32px);
    display: flex;
    flex-direction: column;
    background: var(--surface-2);
    border-radius: 12px;
    box-shadow: 0 16px 48px rgba(0, 0, 0, 0.6);
  }
  h2 { margin: 0; padding: 20px 28px 8px; font-size: 18px; font-weight: 500; }
  .header { padding: 4px 28px 0; }
  .body { padding: 8px 28px; overflow-y: auto; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 20px 16px; }
</style>
