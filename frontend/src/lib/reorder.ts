// ドラッグでの並べ替えの計算(画面に依存しない部分)。
//
// 「すき間」は、項目と項目の間の位置を 0〜n の番号で表す(0 は先頭の前、n は末尾の後)。

/** from 番目の項目を、すき間 gap(元の並びでの番号)へ移した、新しい配列を返す。 */
export function moveItem<T>(list: readonly T[], from: number, gap: number): T[] {
  const out = [...list];
  if (from < 0 || from >= out.length) return out;
  const [item] = out.splice(from, 1);
  // 取り除いた分だけ、後ろのすき間の番号が1つ詰まる。
  const at = Math.max(0, Math.min(out.length, gap > from ? gap - 1 : gap));
  out.splice(at, 0, item);
  return out;
}

/** 動かしても並びが変わらないすき間(自分のすぐ前・すぐ後)かどうか。 */
export function isNoopGap(from: number, gap: number): boolean {
  return gap === from || gap === from + 1;
}

/**
 * 縦に1列に並んだ項目で、縦の位置 y が指すすき間を返す。各項目の縦の中央より下なら、その項目の後ろ。
 * tops / heights ではなく Box を受けるのは、横に並べる gapIndex とそろえるため。
 */
export function verticalGapIndex(boxes: readonly Box[], y: number): number {
  let gap = 0;
  boxes.forEach((b, i) => {
    if (y > (b.top + b.bottom) / 2) gap = i + 1;
  });
  return gap;
}

export interface Box {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

/**
 * ポインターの位置 (x, y) が指すすき間を返す。項目は折り返して複数行に並ぶことがあるので、
 * まず y が収まる行の項目に絞り、その中で x が一番近い項目の、左半分なら前・右半分なら後のすき間にする。
 * どの行にも収まらなければ null(呼び出し側は、直前のすき間のままにする)。
 */
export function gapIndex(boxes: readonly Box[], x: number, y: number): number | null {
  let best = -1;
  let bestDist = Infinity;
  boxes.forEach((b, i) => {
    if (y < b.top || y > b.bottom) return;
    const center = (b.left + b.right) / 2;
    const d = Math.abs(x - center);
    if (d < bestDist) {
      bestDist = d;
      best = i;
    }
  });
  if (best < 0) return null;
  const b = boxes[best];
  return x < (b.left + b.right) / 2 ? best : best + 1;
}
