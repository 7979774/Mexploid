import {
  DEFAULT_ACCENT_COLOR,
  DEFAULT_BASE_COLOR,
  DEFAULT_FONT_FAMILY,
  DEFAULT_THEME_COLOR,
  normalizeFontFamily,
  normalizeSavedColors,
  normalizeSavedFonts,
  normalizeThemeColor,
  type Theme,
} from './theme';
import { clampHistoryMax, normalizeSearchHistory, SEARCH_HISTORY_DEFAULT_MAX } from './searchHistory';
import {
  clampSidebarWidth,
  normalizeCollapsed,
  normalizeFavorites,
  normalizePinned,
  normalizeSavedSearches,
  SIDEBAR_DEFAULT_WIDTH,
  type SavedSearch,
  type SidebarSection,
} from './sidebar';
import type { StatusFilter } from './types';

export type DisplayMode = 'folders' | 'allFolders' | 'files';
export type Layout = 'list' | 'grid';
// 以前あった path・type・fps・status は廃止。保存済みの設定に残っていても、parseViewSettings で title に戻る。
export type SortKey = 'title' | 'date' | 'lastPlayed' | 'duration' | 'size' | 'resolution';

export const SORT_KEYS: readonly SortKey[] = ['title', 'date', 'lastPlayed', 'duration', 'size', 'resolution'];

export interface ColumnVisibility {
  thumbnail: boolean;
  /** サムネイルの上に再生時間を重ねる(サムネイルを出しているときだけ)。 */
  thumbDuration: boolean;
  /** 長さを、文字で出す(サムネイルの上の再生時間とは別)。 */
  duration: boolean;
  /** タイトル(ファイル名)の末尾に、拡張子を付ける。 */
  titleExtension: boolean;
  /** ファイルの種類(MKV など)を、タイトルの下に出す。(以前の項目名は extension) */
  fileType: boolean;
  lastPlayed: boolean;
  resolution: boolean;
  fps: boolean;
  path: boolean;
  size: boolean;
  date: boolean;
}

/** リストの行で、タイトルの下の「補足の行」に並べる項目。並び順は、利用者が変えられる。 */
export type MetaKey = Extract<keyof ColumnVisibility, 'duration' | 'resolution' | 'fps' | 'size' | 'fileType' | 'date'>;

export const DEFAULT_META_ORDER: readonly MetaKey[] = ['duration', 'resolution', 'fps', 'size', 'fileType', 'date'];

/** 保存された並び順を整える。不正な値・重複は除き、足りない項目は既定の順で末尾に足す。 */
export function normalizeMetaOrder(input: unknown): MetaKey[] {
  const out: MetaKey[] = [];
  if (Array.isArray(input)) {
    for (const k of input) {
      if ((DEFAULT_META_ORDER as readonly unknown[]).includes(k) && !out.includes(k as MetaKey)) out.push(k as MetaKey);
    }
  }
  for (const k of DEFAULT_META_ORDER) if (!out.includes(k)) out.push(k);
  return out;
}

export interface ViewSettings {
  display: DisplayMode;
  layout: Layout;
  sortKey: SortKey;
  sortDesc: boolean;
  columns: ColumnVisibility;
  /** 補足の行の並び順。 */
  metaOrder: MetaKey[];
  /** 動画を最後まで見終えたら、同じフォルダの次(タイトルの自然順)の動画を、視聴状態に関わらず自動で再生する。 */
  autoPlayNext: boolean;
  /** メインカラー('#rrggbb')。タイトルバーの色。(項目名は、以前の「テーマカラー」のまま) */
  themeColor: string;
  /** ベースカラー('#rrggbb')。背景と面の色。 */
  baseColor: string;
  /** アクセントカラー('#rrggbb')。ボタン・選択中のフィルタなどの色。 */
  accentColor: string;
  /** 画面全体のフォント(CSS の font-family にそのまま渡す)。 */
  fontFamily: string;
  /** 「その他」から選んだことのあるフォント名(新しい順)。タイルとして並べて、次からも選べるようにする。 */
  fontHistory: string[];
  /** 保存したカスタム色(3つの色選択で共通)。新しい順。 */
  savedColors: string[];
  /** 前回、開いていたフォルダの id(フォルダ表示・すべてのフォルダ表示用)。null は最上位。 */
  lastFolderId: string | null;
  /** 前回の絞り込み。 */
  lastFilter: StatusFilter;
  /** 前回の検索語。 */
  lastSearch: string;
  /** サイドバーを開いているか。 */
  sidebarOpen: boolean;
  /** サイドバーの幅(px)。 */
  sidebarWidth: number;
  /** サイドバーで閉じているグループ。 */
  sidebarCollapsed: SidebarSection[];
  /** お気に入りフォルダ(フルパス)。追加した順。 */
  favoriteFolders: string[];
  /** ピン留めしたフォルダ(フルパス)。フォルダの一覧で、並べ替えに関わらず先頭に出す。 */
  pinnedFolders: string[];
  /** 検索履歴(検索ボックスで Enter を押した検索語)。新しい順。 */
  searchHistory: string[];
  /** 検索履歴を残す件数。0 なら残さない。 */
  searchHistoryMax: number;
  /** 保存した検索。追加した順。 */
  savedSearches: SavedSearch[];
}

/** 表示設定の3色を、テーマにまとめる。 */
export function themeOf(v: ViewSettings): Theme {
  return { base: v.baseColor, main: v.themeColor, accent: v.accentColor };
}

export function defaultViewSettings(): ViewSettings {
  return {
    display: 'folders',
    layout: 'list',
    sortKey: 'title',
    sortDesc: false,
    columns: {
      thumbnail: true,
      thumbDuration: true,
      duration: false,
      titleExtension: true,
      fileType: false,
      lastPlayed: false,
      resolution: false,
      fps: false,
      path: false,
      size: false,
      date: false,
    },
    metaOrder: [...DEFAULT_META_ORDER],
    autoPlayNext: false,
    themeColor: DEFAULT_THEME_COLOR,
    baseColor: DEFAULT_BASE_COLOR,
    accentColor: DEFAULT_ACCENT_COLOR,
    fontFamily: DEFAULT_FONT_FAMILY,
    fontHistory: [],
    savedColors: [],
    lastFolderId: null,
    lastFilter: 'all',
    lastSearch: '',
    sidebarOpen: true,
    sidebarWidth: SIDEBAR_DEFAULT_WIDTH,
    sidebarCollapsed: [],
    favoriteFolders: [],
    pinnedFolders: [],
    searchHistory: [],
    searchHistoryMax: SEARCH_HISTORY_DEFAULT_MAX,
    savedSearches: [],
  };
}

const DISPLAYS: readonly DisplayMode[] = ['folders', 'allFolders', 'files'];
const LAYOUTS: readonly Layout[] = ['list', 'grid'];
const STATUS_FILTERS: readonly StatusFilter[] = ['all', 'unwatched', 'inProgress', 'watched'];

function pick<T extends string>(value: unknown, allowed: readonly T[], fallback: T): T {
  return typeof value === 'string' && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

/**
 * 以前の形式の項目を、いまの項目に読み替える(同じ見た目のままになるように)。
 *   - extension(タイトルの下の MKV など)→ fileType
 *   - duration + durationOnThumb(連動していた)→ thumbDuration と duration(独立)。
 *     以前は、両方オンでサムネイルがあると、長さはサムネイルの上にだけ出て、文字では出なかった。
 */
function migrateOldColumns(columns: ColumnVisibility, cols: Record<string, unknown>, o: Record<string, unknown>): void {
  if (typeof cols.fileType !== 'boolean' && typeof cols.extension === 'boolean') columns.fileType = cols.extension;
  if (typeof cols.thumbDuration !== 'boolean') {
    // 以前の既定値は、どちらもオン。
    const duration = typeof cols.duration === 'boolean' ? cols.duration : true;
    const onThumb = typeof o.durationOnThumb === 'boolean' ? o.durationOnThumb : true;
    columns.thumbDuration = duration && onThumb;
    columns.duration = duration && !(columns.thumbnail && onThumb);
  }
}

/**
 * 保存された JSON から表示設定を復元する。空・壊れた JSON・未知の値・欠けた項目は、
 * すべて既定値で補う(設定の互換性が崩れても起動できるように)。
 */
export function parseViewSettings(json: string): ViewSettings {
  const def = defaultViewSettings();
  if (!json) return def;
  let raw: unknown;
  try {
    raw = JSON.parse(json);
  } catch {
    return def;
  }
  if (typeof raw !== 'object' || raw === null) return def;
  const o = raw as Record<string, unknown>;
  const cols = typeof o.columns === 'object' && o.columns !== null ? (o.columns as Record<string, unknown>) : {};
  const columns = { ...def.columns };
  (Object.keys(columns) as (keyof ColumnVisibility)[]).forEach((k) => {
    if (typeof cols[k] === 'boolean') columns[k] = cols[k] as boolean;
  });
  migrateOldColumns(columns, cols, o);
  const themeColor = normalizeThemeColor(o.themeColor);
  const searchHistoryMax = clampHistoryMax(o.searchHistoryMax);
  return {
    display: pick(o.display, DISPLAYS, def.display),
    layout: pick(o.layout, LAYOUTS, def.layout),
    sortKey: pick(o.sortKey, SORT_KEYS, def.sortKey),
    sortDesc: typeof o.sortDesc === 'boolean' ? o.sortDesc : def.sortDesc,
    columns,
    metaOrder: normalizeMetaOrder(o.metaOrder),
    autoPlayNext: typeof o.autoPlayNext === 'boolean' ? o.autoPlayNext : def.autoPlayNext,
    themeColor,
    baseColor: normalizeThemeColor(o.baseColor, DEFAULT_BASE_COLOR),
    // 古い設定(アクセントの項目なし)は、以前と同じ見た目になるよう、メインカラーと同じ色にする。
    accentColor: normalizeThemeColor(o.accentColor, themeColor),
    fontFamily: normalizeFontFamily(o.fontFamily),
    fontHistory: normalizeSavedFonts(o.fontHistory),
    savedColors: normalizeSavedColors(o.savedColors),
    lastFolderId: typeof o.lastFolderId === 'string' ? o.lastFolderId : null,
    lastFilter: pick(o.lastFilter, STATUS_FILTERS, def.lastFilter),
    lastSearch: typeof o.lastSearch === 'string' ? o.lastSearch : def.lastSearch,
    sidebarOpen: typeof o.sidebarOpen === 'boolean' ? o.sidebarOpen : def.sidebarOpen,
    sidebarWidth: clampSidebarWidth(o.sidebarWidth),
    sidebarCollapsed: normalizeCollapsed(o.sidebarCollapsed),
    favoriteFolders: normalizeFavorites(o.favoriteFolders),
    pinnedFolders: normalizePinned(o.pinnedFolders),
    searchHistory: normalizeSearchHistory(o.searchHistory, searchHistoryMax),
    searchHistoryMax,
    savedSearches: normalizeSavedSearches(o.savedSearches),
  };
}

export function serializeViewSettings(v: ViewSettings): string {
  return JSON.stringify(v);
}

export function cloneViewSettings(v: ViewSettings): ViewSettings {
  return {
    ...v,
    columns: { ...v.columns },
    metaOrder: [...v.metaOrder],
    savedColors: [...v.savedColors],
    fontHistory: [...v.fontHistory],
    sidebarCollapsed: [...v.sidebarCollapsed],
    favoriteFolders: [...v.favoriteFolders],
    pinnedFolders: [...v.pinnedFolders],
    searchHistory: [...v.searchHistory],
    savedSearches: v.savedSearches.map((s) => ({ ...s })),
  };
}
