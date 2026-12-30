<script lang="ts">
  import type { WatchKind } from '../lib/format';
  import Icon from './Icon.svelte';

  let { kind, label, title }: { kind: WatchKind; label: string; title?: string } = $props();
</script>

<span class="pill {kind}" class:iconOnly={!label} {title}>
  {#if kind === 'watched'}<Icon name="check" size={13} />{:else}<i class="dot"></i>{/if}
  {label}
</span>

<style>
  .pill {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 22px;
    padding: 0 9px 0 7px;
    border-radius: 11px;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
    flex: none;
  }
  /* 文字が無いとき(アイコンだけ)は、左右対称の丸いボタンにする。 */
  .iconOnly { width: 22px; padding: 0; justify-content: center; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: currentColor; }
  .unwatched { color: var(--st-new); }
  .inProgress { color: var(--st-progress); }
  .watched { color: var(--st-done); }
  /* 進捗が一目で分かるように、未視聴=空の丸・途中=半分塗り・視聴済み=チェック、と揃える。 */
  .unwatched .dot { background: none; box-shadow: inset 0 0 0 1.5px currentColor; }
  .inProgress .dot { background: linear-gradient(90deg, currentColor 50%, transparent 50%); box-shadow: inset 0 0 0 1.5px currentColor; }
</style>
