// 検索履歴(検索ボックスで Enter を押した検索語を、新しい順に残す)の、画面に依存しないロジック。
import { keywordKey } from './sidebar';

/** 履歴を残す件数の既定値。 */
export const SEARCH_HISTORY_DEFAULT_MAX = 10;
/** 設定できる件数の上限(履歴の一覧が長くなりすぎないように)。 */
export const SEARCH_HISTORY_LIMIT = 50;

/** 件数の設定を 0〜上限の整数に丸める。数値でなければ既定値。0 は「履歴を残さない」。 */
export function clampHistoryMax(v: unknown): number {
  if (typeof v !== 'number' || !Number.isFinite(v)) return SEARCH_HISTORY_DEFAULT_MAX;
  return Math.min(SEARCH_HISTORY_LIMIT, Math.max(0, Math.round(v)));
}

/**
 * 保存された履歴を整える(文字列以外・空・重複を除く。前後の空白は取り、大文字小文字を区別しない重複は
 * 先に出てきた方を残す)。max 件を超える分は、古いもの(末尾)から捨てる。
 */
export function normalizeSearchHistory(input: unknown, max: number = SEARCH_HISTORY_DEFAULT_MAX): string[] {
  if (!Array.isArray(input)) return [];
  const seen = new Set<string>();
  const out: string[] = [];
  for (const k of input) {
    if (typeof k !== 'string') continue;
    const t = k.trim();
    const key = keywordKey(t);
    if (key === '' || seen.has(key)) continue;
    seen.add(key);
    out.push(t);
  }
  return out.slice(0, Math.max(0, max));
}

/** 検索語を先頭に足す。すでにあれば先頭へ移す(重複は1件)。max 件を超えた古いものは捨てる。空の語は足さない。 */
export function addSearchHistory(list: readonly string[], keyword: string, max: number): string[] {
  const t = keyword.trim();
  const key = keywordKey(t);
  if (max <= 0) return [];
  if (key === '') return normalizeSearchHistory(list, max);
  return [t, ...list.filter((k) => keywordKey(k) !== key)].slice(0, max);
}

export function removeSearchHistory(list: readonly string[], keyword: string): string[] {
  const key = keywordKey(keyword);
  return list.filter((k) => keywordKey(k) !== key);
}
