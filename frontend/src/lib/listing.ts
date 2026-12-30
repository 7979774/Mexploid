import { t } from './i18n.svelte';
import { matchesSearch, parseSearch } from './search';
import { folderKey } from './sidebar';
import { compareVideos, naturalCompare } from './sort';
import {
  breadcrumb,
  collectVideos,
  countFor,
  findNode,
  foldersWithVideos,
  homeLabel,
  matchesFilter,
  type FolderNode,
  type Tree,
} from './tree';
import type { StatusFilter, Video } from './types';
import type { SortKey, ViewSettings } from './viewSettings';

export type Row =
  | { kind: 'folder'; node: FolderNode; subtitle: string; count: number; pinned: boolean }
  | { kind: 'file'; video: Video };

export interface Listing {
  title: string;
  /** パンくず(起点を含む)。「ファイル」「すべてのフォルダ」表示では空。 */
  crumbs: FolderNode[];
  rows: Row[];
  /** 「フォルダ」表示で、いま開いているフォルダ(戻る操作の対象を決めるため)。 */
  node: FolderNode;
  canGoUp: boolean;
}

export interface ListInput {
  tree: Tree;
  view: ViewSettings;
  filter: StatusFilter;
  search: string;
  currentId: string | null;
}

/** フォルダの比較関数。日時・サイズなどは配下の集計で並べる。集計が無い(0)ものは末尾。 */
export function compareFolders(key: SortKey, desc: boolean): (a: FolderNode, b: FolderNode) => number {
  const dir = desc ? -1 : 1;
  const numeric = (n: FolderNode): number | null => {
    switch (key) {
      case 'date':
        return n.stats.latestModifiedMs || null;
      case 'lastPlayed':
        return n.stats.latestPlayedMs || null;
      case 'size':
        return n.stats.sizeBytes || null;
      case 'duration':
        return n.stats.durationMs || null;
      default:
        return null;
    }
  };
  const byNumber = key === 'date' || key === 'lastPlayed' || key === 'size' || key === 'duration';
  return (a, b) => {
    if (byNumber) {
      const na = numeric(a);
      const nb = numeric(b);
      if ((na === null) !== (nb === null)) return na === null ? 1 : -1;
      if (na !== null && nb !== null && na !== nb) return (na - nb) * dir;
      return naturalCompare(a.label, b.label);
    }
    // 名前順は、画面に出ている名前(ルートに付けた名前を含む)で並べる。
    return naturalCompare(a.label, b.label) * dir;
  };
}

function folderSubtitle(node: FolderNode, filter: StatusFilter): { text: string; count: number } {
  const subs = node.children.filter((c) => countFor(c, filter) > 0).length;
  const files = node.videos.filter((v) => matchesFilter(v, filter)).length;
  const parts: string[] = [];
  if (subs > 0) parts.push(t('folder.subfolders', { n: subs }));
  if (files > 0) parts.push(t('folder.videos', { n: files }));
  return { text: parts.join(t('common.sep')), count: countFor(node, filter) };
}

/** 画面に出す行(フォルダ・ファイル)を作る。表示モード・フィルタ・検索・並べ替えをすべてここで適用する。 */
export function computeListing(input: ListInput): Listing {
  const { tree, view, filter, currentId } = input;
  // 検索中かどうかは、入力が空かどうか(画面側の判定と同じ)。「-」だけなど、語に解釈できない入力のときは、
  // 検索中の表示(平らな一覧)のまま、すべての動画が対象になる。
  const searching = input.search.trim() !== '';
  const query = parseSearch(input.search);
  const fileCmp = compareVideos(view.sortKey, view.sortDesc);
  // ピン留めしたフォルダは、並べ替え(昇順・降順とも)に関わらず先頭に出す。ピン留め同士・それ以外同士は、並べ替えの順。
  const pinnedKeys = new Set(view.pinnedFolders.map(folderKey));
  const isPinnedNode = (n: FolderNode): boolean => pinnedKeys.has(folderKey(n.id));
  const baseFolderCmp = compareFolders(view.sortKey, view.sortDesc);
  const folderCmp = (a: FolderNode, b: FolderNode): number => {
    const pa = isPinnedNode(a);
    const pb = isPinnedNode(b);
    return pa !== pb ? (pa ? -1 : 1) : baseFolderCmp(a, b);
  };
  const visibleFiles = (videos: Video[]) => videos.filter((v) => matchesFilter(v, filter) && matchesSearch(v, query)).sort(fileCmp);
  const fileRows = (videos: Video[]): Row[] => videos.map((video) => ({ kind: 'file', video }));

  // 検索中は、表示モードに関わらず、該当するファイルを平らに出す。
  if (view.display === 'files') {
    return {
      title: t('listing.allFiles'),
      crumbs: [],
      rows: fileRows(visibleFiles(collectVideos(tree.top))),
      node: tree.top,
      canGoUp: false,
    };
  }

  if (view.display === 'allFolders') {
    // 一覧からフォルダを開いたときは、そのフォルダ直下の動画を出す(戻ると一覧に戻る)。
    if (currentId) {
      const node = findNode(tree, currentId);
      return {
        title: node.label || homeLabel(),
        crumbs: breadcrumb(node),
        rows: fileRows(visibleFiles(node.videos)),
        node,
        canGoUp: true,
      };
    }
    if (searching) {
      return { title: t('listing.allFolders'), crumbs: [], rows: fileRows(visibleFiles(collectVideos(tree.top))), node: tree.top, canGoUp: false };
    }
    const rows: Row[] = foldersWithVideos(tree)
      .filter((n) => n.videos.some((v) => matchesFilter(v, filter)))
      .sort(folderCmp)
      .map((node) => {
        const files = node.videos.filter((v) => matchesFilter(v, filter)).length;
        return { kind: 'folder', node, subtitle: t('folder.videos', { n: files }), count: files, pinned: isPinnedNode(node) } as Row;
      });
    return { title: t('listing.allFolders'), crumbs: [], rows, node: tree.top, canGoUp: false };
  }

  // 階層表示
  const node = findNode(tree, currentId);
  const crumbs = breadcrumb(node);
  const title = node.label || homeLabel();
  const canGoUp = node.parent !== null;
  if (searching) {
    return { title, crumbs, rows: fileRows(visibleFiles(collectVideos(node))), node, canGoUp };
  }
  const folderRows: Row[] = node.children
    .filter((c) => countFor(c, filter) > 0)
    .sort(folderCmp)
    .map((c) => {
      const s = folderSubtitle(c, filter);
      return { kind: 'folder', node: c, subtitle: s.text, count: s.count, pinned: isPinnedNode(c) } as Row;
    });
  return { title, crumbs, rows: [...folderRows, ...fileRows(visibleFiles(node.videos))], node, canGoUp };
}
