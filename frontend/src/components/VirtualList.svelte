<script lang="ts" generics="T">
  import { untrack, type Snippet } from 'svelte';

  // 固定の行の高さで、表示範囲(と上下の余白)の行だけを DOM に置く。数千件でも軽い。
  //
  // columns > 1 のとき(グリッド表示)も、行ごとにまとめて入れ子の {#each} にはしない。1段階の
  // {#each} のまま、各カードの位置(top・left)だけを列数から計算して並べる。入れ子にすると、
  // 選択状態(Set)が変わっても、WebView2 でカードの選択枠が更新されないことがあるため。
  let {
    items,
    rowHeight,
    itemKey,
    row,
    resetKey,
    positions,
    overscan = 6,
    onvisible,
    columns = 1,
    colWidth = 0,
    gap = 0,
    padTop = 0,
    padLeft = 0,
  }: {
    items: readonly T[];
    rowHeight: number;
    itemKey: (item: T) => string;
    row: Snippet<[T, number]>;
    /** スクロール位置を覚えておく単位(フォルダ移動時など)。変わったら、この値に対して以前
     * 覚えていた位置(無ければ先頭)へ移動する。 */
    resetKey?: unknown;
    /** resetKey ごとのスクロール位置を覚えておく場所。渡さなければ、この一覧の中だけで覚える
     * (呼び出し側で共有すれば、リスト・グリッドの切り替えをまたいでも覚えていられる)。 */
    positions?: Map<string, number>;
    overscan?: number;
    /** 表示されている(と、その前後の)行が変わるたびに呼ばれる。表示中の動画の優先取得に使う。 */
    onvisible?: (items: readonly T[]) => void;
    /** 1行に並べる列数(グリッド表示用)。1(既定)ならリストと同じ、1項目1行。 */
    columns?: number;
    /** 列の幅(px)。columns > 1 のときだけ使う。 */
    colWidth?: number;
    /** 列の間の余白(px)。columns > 1 のときだけ使う。 */
    gap?: number;
    /** 領域の上端の余白(px)。columns > 1 のときだけ使う。 */
    padTop?: number;
    /** 領域の左端の余白(px)。columns > 1 のときだけ使う。 */
    padLeft?: number;
  } = $props();

  let scroller = $state<HTMLDivElement>();
  let scrollTop = $state(0);
  let height = $state(0);
  // positions は、呼び出し側から渡されたままの Map をずっと使う(差し替えには対応しない。渡さなければ
  // この一覧専用の Map を1つ作って使い続ける)。あくまで初回の値だけを見るので、意図的に untrack で読む。
  const posMap = untrack(() => positions ?? new Map<string, number>());
  let prevKey: string | undefined;

  function onScroll(): void {
    if (!scroller) return;
    scrollTop = scroller.scrollTop;
    // resetKey が変わる瞬間(フォルダ移動など)には、その時点で items がすでに新しい内容に
    // 差し替わっていて、spacer の高さも変わっている(ブラウザが scrollTop を勝手に詰めてしまって
    // いることがある)。移動してから保存しようとすると間に合わないので、スクロールのたびに、
    // そのとき表示している key(prevKey)へ、こまめに保存しておく。
    if (prevKey !== undefined) posMap.set(prevKey, scrollTop);
  }

  const rowsCount = $derived(Math.max(1, Math.ceil(items.length / columns)));
  const rowStart = $derived(Math.max(0, Math.floor(scrollTop / rowHeight) - overscan));
  const rowEnd = $derived(Math.min(rowsCount, Math.ceil((scrollTop + height) / rowHeight) + overscan));
  const start = $derived(rowStart * columns);
  const end = $derived(Math.min(items.length, rowEnd * columns));
  const visible = $derived(items.slice(start, end));

  $effect(() => {
    onvisible?.(visible);
  });

  // resetKey が変わったら、新しい key で覚えていた位置(無ければ先頭)へ移動する。フォルダを
  // 開き直す・戻る/進むで、同じ組み合わせに戻ったとき、見ていた場所のまま続けられるようにする
  // (離脱した側の位置の保存は、上の onScroll がスクロールのたびに済ませてある)。
  $effect(() => {
    const key = String(resetKey);
    if (key === prevKey) return;
    prevKey = key;
    const restored = posMap.get(key) ?? 0;
    if (scroller) scroller.scrollTop = restored;
    scrollTop = restored;
  });

  /** 指定の項目が見えるようにスクロールする(キーボード操作用)。 */
  export function reveal(index: number): void {
    if (!scroller || index < 0) return;
    const top = Math.floor(index / columns) * rowHeight + padTop;
    if (top < scroller.scrollTop) scroller.scrollTop = top;
    else if (top + rowHeight > scroller.scrollTop + scroller.clientHeight) scroller.scrollTop = top + rowHeight - scroller.clientHeight;
  }
</script>

<div class="scroller" bind:this={scroller} bind:clientHeight={height} onscroll={onScroll}>
  <!-- 行(FileRow/GridCard)は role="option" を持つ。ここに role="listbox" が無いと、選択可能な
       一覧としてスクリーンリーダーに伝わらない(ARIA 的に孤立した option になってしまう)。 -->
  <div class="spacer" role="listbox" aria-multiselectable="true" style:height="{rowsCount * rowHeight + padTop}px">
    {#each visible as item, i (itemKey(item))}
      {@const idx = start + i}
      {#if columns > 1}
        <div
          class="cell"
          style:top="{Math.floor(idx / columns) * rowHeight + padTop}px"
          style:left="{(idx % columns) * (colWidth + gap) + padLeft}px"
          style:width="{colWidth}px"
          style:height="{rowHeight}px"
        >
          {@render row(item, idx)}
        </div>
      {:else}
        <div class="row" style:top="{idx * rowHeight}px" style:height="{rowHeight}px">
          {@render row(item, idx)}
        </div>
      {/if}
    {/each}
  </div>
</div>

<style>
  .scroller { height: 100%; overflow-y: auto; overflow-x: hidden; position: relative; }
  .spacer { position: relative; width: 100%; }
  .row { position: absolute; left: 0; right: 0; }
  .cell { position: absolute; }
</style>
