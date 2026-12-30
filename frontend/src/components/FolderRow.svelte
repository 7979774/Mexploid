<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import { homeLabel, isFullyWatched, type FolderNode } from '../lib/tree';
  import Icon from './Icon.svelte';
  import StatusPill from './StatusPill.svelte';

  let {
    node,
    subtitle,
    pinned = false,
    path = false,
    onopen,
    onmenu,
  }: { node: FolderNode; subtitle: string; pinned?: boolean; path?: boolean; onopen: () => void; onmenu: (e: MouseEvent) => void } = $props();

  // フォルダ配下の視聴状況(全体)。全部見終わっていれば「視聴済み」、そうでなければ未視聴・途中の件数を出す。
  const s = $derived(node.stats);
  const allDone = $derived(isFullyWatched(s));
</script>

<button class="row" onclick={onopen} oncontextmenu={onmenu} title={node.id}>
  <span class="icon" class:done={allDone}><Icon name="folder" size={44} /></span>
  <span class="text">
    <span class="nameLine">
      <span class="name">{node.label || homeLabel()}</span>
      {#if pinned}<span class="pin" title={t('folder.pinned')} aria-label={t('folder.pinned')}><Icon name="pin" size={14} /></span>{/if}
    </span>
    <span class="sub">{subtitle}{#if path && node.parent}<span class="dim">{t('common.sep')}{node.id}</span>{/if}</span>
  </span>
  <span class="pills">
    {#if s.unwatched > 0}<StatusPill kind="unwatched" label={t('folder.unwatchedCount', { n: s.unwatched })} title={t('folder.unwatchedHint')} />{/if}
    {#if s.inProgress > 0}<StatusPill kind="inProgress" label={t('folder.inProgressCount', { n: s.inProgress })} title={t('folder.inProgressHint')} />{/if}
    {#if allDone}<StatusPill kind="watched" label={t('folder.allWatched')} />{/if}
  </span>
</button>

<style>
  .row {
    display: flex;
    align-items: center;
    gap: 16px;
    width: 100%;
    height: 100%;
    padding: 0 20px;
    text-align: left;
  }
  .row:hover { background: var(--surface); }
  .icon { color: color-mix(in srgb, var(--text) 22%, var(--bg)); }
  .icon.done { color: color-mix(in srgb, var(--st-done) 35%, var(--bg)); }
  .text { display: flex; flex-direction: column; gap: 3px; min-width: 0; flex: 1; }
  .nameLine { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .name { font-size: 17px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pin { display: flex; flex: none; color: var(--link); }
  .sub { font-size: 13px; color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dim { opacity: 0.7; }
  .pills { display: flex; gap: 6px; padding-right: 8px; }
</style>
