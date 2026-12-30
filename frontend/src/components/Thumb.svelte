<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import { api } from '../lib/api';
  import { formatDuration, isNew, watchedPositionPercent, watchInfo } from '../lib/format';
  import type { Video } from '../lib/types';
  import Icon from './Icon.svelte';

  let {
    video,
    width,
    height,
    showDuration = false,
  }: { video: Video; width: number; height: number; showDuration?: boolean } = $props();

  const src = $derived(api.thumbUrl(video));
  let failedSrc = $state('');
  const failed = $derived(failedSrc === src);
  const dur = $derived(showDuration ? formatDuration(video.durationMs) : '');
  const info = $derived(watchInfo(video));
  const watchedPct = $derived(watchedPositionPercent(video));
  const fresh = $derived(isNew(video));
  // リスト表示の小さいサムネ(高さ 72px)では、リボンも小さくする。
  const small = $derived(height < 100);
</script>

<div class="thumb {info.kind}" style:width="{width}px" style:height="{height}px">
  {#if failed}
    <div class="ph"><Icon name="play" size={Math.round(height * 0.4)} /></div>
  {:else}
    <!-- 表示された行・カードだけがマウントされるので、サムネイルは表示された分だけ生成される。 -->
    <img {src} alt="" draggable="false" onerror={() => (failedSrc = src)} />
  {/if}

  <!-- 印は新着(未視聴で、更新日時が NEW_WITHIN_DAYS 日以内)の NEW だけ。左上の角を斜めに横切るリボン。
       視聴済みの印は出さない。途中は下の進捗バーで示す。古い未視聴は、行・カードの「未視聴」ピルで分かる。 -->
  {#if fresh}
    <span class="ribbon" class:small aria-label={t('thumb.new')}><span>NEW</span></span>
  {/if}

  {#if dur}<span class="dur">{dur}</span>{/if}
  {#if info.kind === 'inProgress'}
    <span class="bar" title={info.label}><span style:width="{info.percent > 0 ? info.percent : 6}%"></span></span>
  {:else if watchedPct > 0}
    <span class="bar watched" title={t('thumb.watchedTo', { n: watchedPct })}><span style:width="{watchedPct}%"></span></span>
  {/if}
</div>

<style>
  .thumb {
    position: relative;
    flex: none;
    /* グリッド表示ではカードの角に直接くっつく(隙間なし)ので、カードの角丸(--radius)と揃える。
       揃っていないと、選択時の枠(カードの角丸に沿う)から、サムネイルの角がわずかにはみ出して見える。 */
    border-radius: var(--radius);
    overflow: hidden;
    background: var(--surface-2);
  }
  img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .ph { width: 100%; height: 100%; display: grid; place-items: center; color: var(--surface-3); }
  /* コーナーリボン: 左上の角に --s 四方の枠(はみ出しは切り取る)を置き、その中で帯を -45° に回す。
     帯の中心を角から (0.34s, 0.34s) に置き(= 中心線は角から斜めに 0.68s)、太さ 0.32s、長さ 1.9s。
     枠の外にはみ出す帯の両端は、枠と、サムネイル自身の overflow: hidden(角の丸みも含む)で
     切り取られ、角を斜めに横切って見える。
     控えめに: 塗りつぶさず、暗い半透明の下地に色付きの文字だけ(縁の線は付けない)。
     通常(グリッド)は --s = 44px、リスト用の小さいサムネでは 34px。 */
  .ribbon {
    --s: 44px;
    position: absolute;
    left: 0;
    top: 0;
    width: var(--s);
    height: var(--s);
    overflow: hidden;
    pointer-events: none;
  }
  .ribbon.small { --s: 34px; }
  .ribbon > span {
    position: absolute;
    /* 帯の中心を (0.34s, 0.34s) に置く: left = 0.34s - 長さ/2, top = 0.34s - 太さ/2。 */
    left: calc(var(--s) * -0.61);
    top: calc(var(--s) * 0.18);
    width: calc(var(--s) * 1.9);
    height: calc(var(--s) * 0.32);
    transform: rotate(-45deg);
    text-align: center;
    font-size: 9px;
    line-height: calc(var(--s) * 0.32);
    font-weight: 700;
    letter-spacing: 0.08em;
    color: var(--ribbon-fg); /* アクセントカラー(暗い帯の上で読める色に調整済み) */
    background: rgba(12, 14, 20, 0.74);
  }
  .ribbon.small > span { font-size: 8px; letter-spacing: 0.06em; }
  .dur {
    position: absolute;
    right: 4px;
    bottom: 6px;
    padding: 0 5px;
    font-size: 12px;
    line-height: 18px;
    font-weight: 600;
    background: rgba(0, 0, 0, 0.72);
    border-radius: 3px;
  }
  .bar { position: absolute; left: 0; right: 0; bottom: 0; height: 4px; background: rgba(0, 0, 0, 0.55); }
  .bar > span { display: block; height: 100%; background: var(--st-progress); }
  /* 視聴済みの参考表示: 「まだ途中」に見えないよう、視聴済みの色を控えめにしたものにする。 */
  .bar.watched > span { background: var(--st-done); opacity: 0.55; }
</style>
