<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import type { Snippet } from 'svelte';
  import { homeLabel, type FolderNode } from '../lib/tree';
  import Icon from './Icon.svelte';

  let {
    crumbs,
    label = '',
    onnavigate,
    children,
  }: {
    crumbs: FolderNode[];
    label?: string;
    onnavigate: (id: string | null) => void;
    /** バーの右端(右下)に出す内容。動作中の状態表示など。 */
    children?: Snippet;
  } = $props();
</script>

<nav aria-label={t('nav.breadcrumb')}>
  <!-- 長いパスは、この領域の中で切り取る(右端の内容を押し出さない)。 -->
  <div class="crumbs">
    <span class="folder"><Icon name="folder" size={22} /></span>
    {#if crumbs.length === 0}<span class="cur">{label}</span>{/if}
    {#each crumbs as c, i (c.id + i)}
      {#if i > 0}<span class="sep"><Icon name="chevron" size={16} /></span>{/if}
      {#if i === crumbs.length - 1}
        <span class="cur">{c.label || homeLabel()}</span>
      {:else}
        <button class="seg" onclick={() => onnavigate(i === 0 ? null : c.id)}>{c.label || homeLabel()}</button>
      {/if}
    {/each}
  </div>
  {#if children}<div class="right">{@render children()}</div>{/if}
</nav>

<style>
  nav {
    display: flex;
    align-items: center;
    gap: 16px;
    height: 34px;
    padding: 0 16px;
    background: var(--bar-dim); /* メインカラー(タイトルバーより少し暗く) */
    color: var(--on-bar);
    font-size: 13px;
    overflow: hidden;
    white-space: nowrap;
  }
  .crumbs { display: flex; align-items: center; gap: 4px; flex: 1; min-width: 0; overflow: hidden; }
  .right { display: flex; align-items: center; gap: 10px; flex: 0 1 auto; min-width: 0; margin-left: auto; }
  .folder { opacity: 0.8; margin-right: 6px; display: flex; }
  .sep { display: flex; opacity: 0.7; }
  .seg { opacity: 0.85; padding: 3px 4px; border-radius: 4px; }
  .seg:hover { background: var(--bar-hover); opacity: 1; }
  .cur { font-weight: 600; padding: 3px 4px; }
</style>
