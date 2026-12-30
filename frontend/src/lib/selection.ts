/**
 * 一覧の複数選択(視聴済み・未視聴のまとめ変更などに使う)。クリックの修飾キーから、次の選択状態を
 * 計算する純粋な部分だけをここに切り出す(テストしやすいように。実際の状態は state.svelte.ts が持つ)。
 */

export interface ClickModifiers {
  /** Ctrl/Cmd: そのクリック分だけ選択に加える/外す。 */
  toggle: boolean;
  /** Shift: 基準(anchor)から、order の並びでの範囲を選択する。 */
  range: boolean;
}

export interface SelectionResult {
  selected: Set<string>;
  /** 次の基準(Shift 範囲選択・キーボード操作の起点)。 */
  anchor: string | null;
}

/**
 * 一覧の行をクリックしたときの、次の選択状態を返す。
 *  - Shift: anchor から path までの範囲(order の並び順)を選ぶ。anchor が無い/order に無ければ、
 *    下の「そのクリックだけ」にする。範囲選択では、anchor 自体は動かさない(Explorer と同じ)。
 *  - Ctrl/Cmd: path だけを選択に対して足す/外す(トグル)。
 *  - どちらも無ければ、path の1件だけを選ぶ(既存の選択は捨てる)。
 */
export function nextSelection(
  current: ReadonlySet<string>,
  anchor: string | null,
  path: string,
  mod: ClickModifiers,
  order: readonly string[],
): SelectionResult {
  if (mod.range && anchor !== null) {
    const i0 = order.indexOf(anchor);
    const i1 = order.indexOf(path);
    if (i0 >= 0 && i1 >= 0) {
      const [lo, hi] = i0 < i1 ? [i0, i1] : [i1, i0];
      return { selected: new Set(order.slice(lo, hi + 1)), anchor };
    }
  }
  if (mod.toggle) {
    const next = new Set(current);
    if (next.has(path)) next.delete(path);
    else next.add(path);
    return { selected: next, anchor: path };
  }
  return { selected: new Set([path]), anchor: path };
}
