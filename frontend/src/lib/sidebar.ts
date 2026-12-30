// サイドバー(お気に入りフォルダ・保存した検索)の、画面に依存しないロジック。
import { moveItem } from './reorder';

export const SIDEBAR_MIN_WIDTH = 160;
export const SIDEBAR_MAX_WIDTH = 400;
export const SIDEBAR_DEFAULT_WIDTH = 220;

/** サイドバーの、開閉できるグループ。 */
export type SidebarSection = 'favorites' | 'searches';
const SIDEBAR_SECTIONS: readonly SidebarSection[] = ['favorites', 'searches'];

/** 閉じているグループの一覧を整える(未知の値・重複を除く)。 */
export function normalizeCollapsed(input: unknown): SidebarSection[] {
  if (!Array.isArray(input)) return [];
  return SIDEBAR_SECTIONS.filter((s) => input.includes(s));
}

/** グループの開閉を切り替える(閉じていれば開き、開いていれば閉じる)。 */
export function toggleSection(collapsed: readonly SidebarSection[], section: SidebarSection): SidebarSection[] {
  return collapsed.includes(section) ? collapsed.filter((s) => s !== section) : [...collapsed, section];
}

/** 保存した検索。name は表示名(既定はキーワードそのもの)、keyword は検索ボックスに入れる語。 */
export interface SavedSearch {
  name: string;
  keyword: string;
}

/** サイドバーの幅を、使える範囲に丸める。数値でなければ既定の幅。 */
export function clampSidebarWidth(v: unknown): number {
  if (typeof v !== 'number' || !Number.isFinite(v)) return SIDEBAR_DEFAULT_WIDTH;
  return Math.round(Math.min(SIDEBAR_MAX_WIDTH, Math.max(SIDEBAR_MIN_WIDTH, v)));
}

/** フォルダ(フルパス)を比べるためのキー。Windows のパスは大文字小文字を区別せず、区切りも揃える。 */
export function folderKey(id: string): string {
  return id.replace(/\//g, '\\').replace(/\\+$/, '').toLowerCase();
}

/** お気に入りの一覧を整える(文字列以外・空・重複を除く。重複は最初のものを残す)。 */
export function normalizeFavorites(input: unknown): string[] {
  if (!Array.isArray(input)) return [];
  const seen = new Set<string>();
  const out: string[] = [];
  for (const f of input) {
    if (typeof f !== 'string' || folderKey(f) === '') continue;
    const k = folderKey(f);
    if (seen.has(k)) continue;
    seen.add(k);
    out.push(f);
  }
  return out;
}

export function isFavorite(list: readonly string[], id: string): boolean {
  const k = folderKey(id);
  return list.some((f) => folderKey(f) === k);
}

/** 末尾に足す(既にあれば、そのまま)。空のフォルダ(仮想の最上位)は足さない。 */
export function addFavorite(list: readonly string[], id: string): string[] {
  if (folderKey(id) === '' || isFavorite(list, id)) return [...list];
  return [...list, id];
}

export function removeFavorite(list: readonly string[], id: string): string[] {
  const k = folderKey(id);
  return list.filter((f) => folderKey(f) !== k);
}

export function toggleFavorite(list: readonly string[], id: string): string[] {
  return isFavorite(list, id) ? removeFavorite(list, id) : addFavorite(list, id);
}

/**
 * お気に入り id を、位置 gap の手前へ移す(ドラッグ並べ替え用)。gap は「項目と項目の間」の番号で、
 * 0 が先頭の手前、list.length が末尾の後ろ。自分自身の手前・直後への移動(位置が変わらない)や、
 * 一覧に無い id は、そのままのコピーを返す。gap は 0〜list.length に丸める。元の配列は変えない。
 */
export function moveFavorite(list: readonly string[], id: string, gap: number): string[] {
  return moveKeyed(list, (f) => folderKey(f), folderKey(id), gap);
}

/** moveFavorite / moveSavedSearch の共通処理。key が一致する項目を、gap の手前へ移す(新しい配列を返す)。 */
function moveKeyed<T>(list: readonly T[], keyOf: (item: T) => string, key: string, gap: number): T[] {
  const from = list.findIndex((item) => keyOf(item) === key);
  if (from < 0 || !Number.isFinite(gap)) return [...list];
  return moveItem(list, from, Math.trunc(gap));
}

// ピン留めしたフォルダ(一覧の先頭に固定)も、お気に入りと同じ「フォルダのフルパスの一覧」なので、
// 同じ処理を使う(保存場所と意味が別なだけ)。
export const normalizePinned = normalizeFavorites;
export const isPinned = isFavorite;
export const togglePinned = toggleFavorite;

/** 検索語の比較用(前後の空白と大文字小文字を無視する。検索そのものの判定と同じ扱い)。 */
export function keywordKey(keyword: string): string {
  return keyword.trim().toLowerCase();
}

/** 保存した検索の一覧を整える(不正な項目・重複を除く。名前が空ならキーワードを名前にする)。 */
export function normalizeSavedSearches(input: unknown): SavedSearch[] {
  if (!Array.isArray(input)) return [];
  const seen = new Set<string>();
  const out: SavedSearch[] = [];
  for (const item of input) {
    if (typeof item !== 'object' || item === null) continue;
    const o = item as Record<string, unknown>;
    const keyword = typeof o.keyword === 'string' ? o.keyword.trim() : '';
    if (keyword === '') continue;
    const k = keywordKey(keyword);
    if (seen.has(k)) continue;
    seen.add(k);
    const name = typeof o.name === 'string' ? o.name.trim() : '';
    out.push({ name: name || keyword, keyword });
  }
  return out;
}

export function findSavedSearch(list: readonly SavedSearch[], keyword: string): SavedSearch | undefined {
  const k = keywordKey(keyword);
  return k === '' ? undefined : list.find((s) => keywordKey(s.keyword) === k);
}

/** 末尾に足す。空のキーワードや、保存済みのキーワードは足さない。 */
export function addSavedSearch(list: readonly SavedSearch[], keyword: string): SavedSearch[] {
  const kw = keyword.trim();
  if (kw === '' || findSavedSearch(list, kw)) return list.map((s) => ({ ...s }));
  return [...list.map((s) => ({ ...s })), { name: kw, keyword: kw }];
}

export function removeSavedSearch(list: readonly SavedSearch[], keyword: string): SavedSearch[] {
  const k = keywordKey(keyword);
  return list.filter((s) => keywordKey(s.keyword) !== k).map((s) => ({ ...s }));
}

/**
 * 保存した検索 keyword を、位置 gap の手前へ移す(ドラッグ並べ替え用)。gap の意味は moveFavorite と同じ
 * (0 が先頭の手前、list.length が末尾の後ろ)。位置が変わらないとき・一覧に無いときは、そのままのコピー。
 */
export function moveSavedSearch(list: readonly SavedSearch[], keyword: string, gap: number): SavedSearch[] {
  return moveKeyed(list.map((s) => ({ ...s })), (s) => keywordKey(s.keyword), keywordKey(keyword), gap);
}

/** 表示名を変える。空にしたときは、キーワードに戻す。 */
export function renameSavedSearch(list: readonly SavedSearch[], keyword: string, name: string): SavedSearch[] {
  const k = keywordKey(keyword);
  return list.map((s) => (keywordKey(s.keyword) === k ? { ...s, name: name.trim() || s.keyword } : { ...s }));
}
