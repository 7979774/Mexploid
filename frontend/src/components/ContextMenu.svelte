<script module lang="ts">
  import type { IconName } from './Icon.svelte';

  export interface MenuItem {
    id: string;
    label: string;
    icon: IconName;
  }
</script>

<script lang="ts">
  import Icon from './Icon.svelte';

  let {
    x,
    y,
    items,
    onselect,
    onclose,
  }: {
    x: number;
    y: number;
    items: MenuItem[];
    onselect: (id: string) => void;
    onclose: () => void;
  } = $props();

  let el = $state<HTMLDivElement>();
  // 画面の外にはみ出さないよう、表示後に位置を補正する。
  const pos = $derived.by(() => {
    const w = el?.offsetWidth ?? 220;
    const h = el?.offsetHeight ?? items.length * 40 + 12;
    return { left: Math.max(4, Math.min(x, window.innerWidth - w - 4)), top: Math.max(4, Math.min(y, window.innerHeight - h - 4)) };
  });

  $effect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onclose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<!-- 背景クリックで閉じる(右クリックでも閉じる) -->
<div class="backdrop" role="presentation" onclick={onclose} oncontextmenu={(e) => { e.preventDefault(); onclose(); }}></div>
<div class="menu" role="menu" bind:this={el} style:left="{pos.left}px" style:top="{pos.top}px">
  {#each items as it (it.id)}
    <button role="menuitem" onclick={() => onselect(it.id)}>
      <Icon name={it.icon} size={20} />
      <span>{it.label}</span>
    </button>
  {/each}
</div>

<style>
  .backdrop { position: fixed; inset: 0; z-index: 50; }
  .menu {
    position: fixed;
    z-index: 51;
    min-width: 220px;
    padding: 6px;
    border-radius: 10px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    box-shadow: 0 8px 28px rgba(0, 0, 0, 0.5);
  }
  button { display: flex; align-items: center; gap: 12px; width: 100%; height: 38px; padding: 0 12px; border-radius: 6px; text-align: left; }
  button:hover { background: var(--surface-3); }
</style>
