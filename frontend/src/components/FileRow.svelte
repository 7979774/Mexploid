<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import {
    baseName,
    displayTitle,
    extension,
    formatDateTime,
    formatDuration,
    formatFps,
    formatResolution,
    formatSize,
    liveDisplay,
    livePositionLabel,
    resumeLabel,
  } from '../lib/format';
  import type { LivePlayback, Video } from '../lib/types';
  import type { MetaKey, ViewSettings } from '../lib/viewSettings';
  import Icon from './Icon.svelte';
  import StatusPill from './StatusPill.svelte';
  import Thumb from './Thumb.svelte';

  let {
    video,
    view,
    selectedPaths,
    live,
    last = false,
    onselect,
    onplay,
    onmenu,
  }: {
    video: Video;
    view: ViewSettings;
    /** 選択中のパス。ここで直接 .has() を読んで selected を作る(親でまとめて真偽値を計算するより、
     * この行自身が読みに行くほうが、確実に再描画される)。 */
    selectedPaths: ReadonlySet<string>;
    /** 今まさに再生中の動画の位置(この行のものとは限らない)。一覧本体を作り直さずに、
     * 途中の表示だけをその場で上書きするために使う。 */
    live: LivePlayback | null;
    /** 最後に再生した動画(タイトルを青で強調)。 */
    last?: boolean;
    /** Ctrl/Cmd・Shift で複数選択できるよう、クリックの MouseEvent をそのまま渡す。 */
    onselect: (e: MouseEvent) => void;
    onplay: () => void;
    onmenu: (e: MouseEvent) => void;
  } = $props();

  const selected = $derived(selectedPaths.has(video.path));
  // 表示用の状態(再生中ならその位置で上書きした動画・視聴状況・再生中バッジ)をまとめて計算する
  // (一覧本体の video 自体は書き換えない。GridCard と共通のロジック)。
  const { displayVideo, info, liveHere } = $derived(liveDisplay(video, live));
  const cols = $derived(view.columns);
  const overlay = $derived(cols.thumbnail && cols.thumbDuration);
  const title = $derived(displayTitle(video.path, cols.titleExtension));

  const metaText: Record<MetaKey, (v: Video) => string> = {
    duration: (v) => formatDuration(v.durationMs),
    resolution: (v) => formatResolution(v.width, v.height),
    fps: (v) => formatFps(v.fps),
    size: (v) => formatSize(v.sizeBytes),
    fileType: (v) => extension(v.path).toUpperCase(),
    date: (v) => formatDateTime(v.modifiedAt),
  };
  // タイトルの下に並べる補足情報。表示する項目だけを、表示設定の並び順で出す。
  // (最後に再生した日時は、ここではなく視聴ラベルの下に出す。)
  const meta = $derived(
    view.metaOrder
      .filter((k) => cols[k])
      .map((k) => metaText[k](video))
      .filter((s) => s !== ''),
  );
  const resume = $derived(resumeLabel(displayVideo));
  // 「未視聴」なのに再生日時が出ると紛らわしいので、途中・視聴済みのときだけ出す。
  // (開いてすぐ閉じただけ(5秒未満)でも、最終再生日時は更新されるため、未視聴のまま日付が付くことがある)
  const lastPlayed = $derived(
    cols.lastPlayed && info.kind !== 'unwatched' && video.lastPlayedAt ? formatDateTime(video.lastPlayedAt) : '',
  );
</script>

<div
  class="row {info.kind}"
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
  {#if cols.thumbnail}
    <Thumb video={displayVideo} width={128} height={72} showDuration={overlay} />
  {:else}
    <span class="noThumb"><Icon name="file" size={28} /></span>
  {/if}
  <div class="text">
    <span class="title" title={baseName(video.path)}>{title}</span>
    {#if cols.path}<span class="sub path">{video.path}</span>{/if}
    {#if meta.length > 0 || resume}
      <span class="sub">
        {meta.join(t('common.sep'))}{#if resume}{#if meta.length > 0}{t('common.sep')}{/if}<span class="resume">{resume}</span>{/if}
      </span>
    {/if}
  </div>
  <div class="status">
    {#if liveHere}
      <span class="live" title={t('live.playingHint')}><Icon name="play" size={11} />{t('live.playing')}</span>
      <span class="livePos">{livePositionLabel(liveHere.positionMs, liveHere.durationMs)}</span>
    {:else}
      <StatusPill kind={info.kind} label={info.shortLabel} title={info.label} />
      {#if lastPlayed}<span class="played" title={t('file.lastPlayedHint')}>{lastPlayed}</span>{/if}
    {/if}
  </div>
  <button
    class="more"
    title={t('common.menu')}
    aria-label={t('common.menu')}
    onclick={(e) => {
      e.stopPropagation();
      onmenu(e);
    }}
  >
    <Icon name="more" size={22} />
  </button>
</div>

<style>
  .row {
    position: relative;
    display: flex;
    align-items: center;
    gap: 16px;
    height: 100%;
    padding: 0 8px 0 20px;
    cursor: default;
    /* クリックで選択すると、この行(tabindex="-1")にフォーカスが移る。その後、何かキーを押すと、
       ブラウザが既定のフォーカス枠(未指定の黒っぽい線)を出すことがある。選択の見た目は自前で
       出しているので、既定の枠は要らない。 */
    outline: none;
  }
  .row:hover { background: var(--surface); }
  .row.selected { background: var(--surface-2); }
  /* 選択中は、左端に帯を付けて、背景色の違いだけより分かりやすくする。 */
  .row.selected::before { content: ''; position: absolute; left: 0; top: 0; bottom: 0; width: 4px; background: var(--accent); }
  .noThumb { width: 40px; display: grid; place-items: center; color: var(--text-dim); }
  .text { display: flex; flex-direction: column; gap: 4px; min-width: 0; flex: 1; }
  .title { font-size: 15px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { font-size: 12.5px; color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .path { font-size: 12px; }
  .resume { color: var(--st-progress); font-weight: 600; }
  .status { display: flex; flex-direction: column; align-items: flex-end; gap: 4px; flex: none; }
  .played { font-size: 11.5px; color: var(--text-dim); white-space: nowrap; }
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
  .watched .title { color: var(--text-watched); }
  .last .title { color: var(--link); }
  .more { width: 36px; height: 36px; border-radius: 50%; display: grid; place-items: center; color: var(--text-dim); }
  .more:hover { color: var(--accent-fg); }
</style>
