<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import { baseName, displayTitle, formatDuration, liveDisplay, livePositionLabel } from '../lib/format';
  import type { Row } from '../lib/listing';
  import { homeLabel, isFullyWatched } from '../lib/tree';
  import type { LivePlayback } from '../lib/types';
  import type { ViewSettings } from '../lib/viewSettings';
  import Icon from './Icon.svelte';
  import StatusPill from './StatusPill.svelte';
  import Thumb from './Thumb.svelte';

  let {
    item,
    view,
    selectedPaths,
    live,
    last = false,
    onselect,
    onplay,
    onopen,
    onmenu,
  }: {
    item: Row;
    view: ViewSettings;
    /**
     * 選択中のパス。ここで直接 .has() を読んで selected を作る(親側であらかじめ真偽値にして渡すと、
     * 深くネストした VirtualList 経由では、選択が変わっても再描画されないことがあったため)。
     */
    selectedPaths: ReadonlySet<string>;
    /** 今まさに再生中の動画の位置(この項目のものとは限らない)。一覧本体を作り直さずに、
     * 途中の表示だけをその場で上書きするために使う。 */
    live: LivePlayback | null;
    last?: boolean;
    /** Ctrl/Cmd・Shift で複数選択できるよう、クリックの MouseEvent をそのまま渡す。 */
    onselect: (e: MouseEvent) => void;
    onplay: () => void;
    onopen: () => void;
    onmenu: (e: MouseEvent) => void;
  } = $props();

  const selected = $derived(item.kind === 'file' && selectedPaths.has(item.video.path));
</script>

{#if item.kind === 'folder'}
  {@const s = item.node.stats}
  <button class="card folder" onclick={onopen} oncontextmenu={onmenu} title={item.node.id}>
    {#if item.pinned}<span class="pinMark" title={t('folder.pinned')} aria-label={t('folder.pinned')}><Icon name="pin" size={16} /></span>{/if}
    <span class="folderIcon"><Icon name="folder" size={72} /></span>
    <span class="name">{item.node.label || homeLabel()}</span>
    <span class="sub">{item.subtitle}</span>
    <span class="pills">
      {#if s.unwatched > 0}<StatusPill kind="unwatched" label={t('folder.unwatchedCount', { n: s.unwatched })} />{/if}
      {#if s.inProgress > 0}<StatusPill kind="inProgress" label={t('folder.inProgressCount', { n: s.inProgress })} />{/if}
      {#if isFullyWatched(s)}<StatusPill kind="watched" label={t('folder.allWatched')} />{/if}
    </span>
  </button>
{:else}
  {@const video = item.video}
  {@const { displayVideo, info, liveHere } = liveDisplay(video, live)}
  <!-- 選択枠(.ring)は、色を切り替えるのではなく、選択中だけ独立した要素として作る/消す。
       以前、グリッドが「行ごとにまとめた配列を入れ子の {#each} で描く」方式だったときは、
       行の高さが想定(GRID_ROW)からずれると、後で描かれる下の行のカードが、上の行のカードの
       枠に重なって隠してしまうことがあった(枠自体は付いていたが、見た目上は上の辺しか
       見えなかった)。今は1段階の {#each} で各カードの位置を直接計算しており、その重なりは
       起きないはずだが、念のため独立した要素のままにしておく。
       枠は .card 自身の中に置く(まわりの入れ物のサイズに頼ると、行間の余白の分だけ、
       ぴったりカードに沿わないことがあったため)。 -->
  <div
    class="card file {info.kind}"
    class:selected
    class:last
    role="option"
    aria-selected={selected}
    tabindex="-1"
    onclick={onselect}
    ondblclick={onplay}
    oncontextmenu={(e) => {
      e.preventDefault();
      onmenu(e);
    }}
    onkeydown={(e) => e.key === 'Enter' && onplay()}
  >
    {#if view.columns.thumbnail}
      <Thumb video={displayVideo} width={220} height={124} showDuration={view.columns.thumbDuration} />
    {/if}
    <span class="name" title={baseName(video.path)}>{displayTitle(video.path, view.columns.titleExtension)}</span>
    <span class="sub" class:stack={!!liveHere}>
      {#if liveHere}
        <span class="live" title={t('live.playingHint')}><Icon name="play" size={11} />{t('live.playing')}</span>
        <span class="livePos">{livePositionLabel(liveHere.positionMs, liveHere.durationMs)}</span>
      {:else}
        <StatusPill kind={info.kind} label={info.shortLabel} title={info.label} />
        {#if view.columns.duration}{formatDuration(video.durationMs)}{/if}
      {/if}
    </span>
    {#if selected}<div class="ring" aria-hidden="true"></div>{/if}
  </div>
{/if}

<style>
  .card {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 6px;
    width: 220px;
    /* VirtualList 側の1行分の高さの中で、上に少し余白を作る(行どうしの間隔)。 */
    margin-top: 8px;
    padding: 0;
    text-align: left;
    border-radius: var(--radius);
    cursor: default;
    /* クリックで選択すると、このカード(tabindex="-1")にフォーカスが移る。その後、何かキーを押すと、
       ブラウザが既定のフォーカス枠(未指定の黒っぽい線)を出すことがある。選択の見た目は自前で
       出しているので、既定の枠は要らない。 */
    outline: none;
  }
  .card.file:hover { background: var(--surface); }
  .card.selected { background: var(--surface-2); }
  /* 選択枠: 選択中だけ存在する、独立した要素(カード自身の外側に2pxはみ出して描く)。 */
  .ring {
    position: absolute;
    inset: -2px;
    border: 2px solid var(--accent);
    border-radius: calc(var(--radius) + 2px);
    box-sizing: border-box;
    pointer-events: none;
  }
  .folder { align-items: center; justify-content: center; height: 152px; background: var(--surface); gap: 4px; }
  .folderIcon { color: color-mix(in srgb, var(--text) 22%, var(--bg)); }
  .pinMark { position: absolute; top: 8px; right: 8px; display: flex; color: var(--link); }
  .name {
    padding: 0 4px;
    font-size: 13.5px;
    line-height: 1.3;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .folder .name { -webkit-line-clamp: 1; line-clamp: 1; max-width: 200px; text-align: center; }
  .sub { display: flex; align-items: center; gap: 8px; padding: 0 4px; font-size: 12px; color: var(--text-dim); min-height: 22px; }
  .sub.stack { flex-direction: column; align-items: flex-start; gap: 2px; }
  .folder .sub { min-height: 0; }
  .pills { display: flex; gap: 4px; flex-wrap: wrap; justify-content: center; }
  .live {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 22px;
    padding: 0 9px;
    border-radius: 11px;
    background: var(--accent);
    color: var(--on-accent);
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
  }
  .livePos { font-size: 11.5px; color: var(--text-dim); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .watched .name { color: var(--text-watched); }
  .last .name { color: var(--link); }
</style>
