import { statusOf } from './format';
import { t } from './i18n.svelte';
import type { StatusFilter, Video } from './types';

/** サブツリー全体の集計。フィルタ後の件数やフォルダの並べ替えに使う。 */
export interface Stats {
  total: number;
  unwatched: number;
  inProgress: number;
  watched: number;
  sizeBytes: number;
  durationMs: number;
  latestModifiedMs: number;
  latestPlayedMs: number;
}

export interface FolderNode {
  /** フォルダのフルパス(ルートを束ねる仮想ノードは空文字)。 */
  id: string;
  /** フォルダ名(パスの最後の要素)。並べ替えや照合の基準で、名前を付けても変わらない。 */
  name: string;
  /**
   * 画面に出す名前。ルートは、付けた名前、無ければフォルダ名で、同名のルートがあるときはドライブなどを添える。
   * ルート以外は name と同じ。
   */
  label: string;
  parent: FolderNode | null;
  children: FolderNode[];
  /** このフォルダ直下の動画。 */
  videos: Video[];
  /** 配下(再帰)の集計。 */
  stats: Stats;
}

export interface Tree {
  /** 表示の起点。ルートが1つならそのルートフォルダ、複数なら仮想ノード。 */
  top: FolderNode;
  byId: Map<string, FolderNode>;
}

const SEP = '\\';

/** 起点(登録フォルダが複数のときの、ルートを束ねる仮想ノード)の表示名。 */
export function homeLabel(): string {
  return t('folder.home');
}

function emptyStats(): Stats {
  return { total: 0, unwatched: 0, inProgress: 0, watched: 0, sizeBytes: 0, durationMs: 0, latestModifiedMs: 0, latestPlayedMs: 0 };
}

/** フォルダ配下の動画を、1本以上あって、全部視聴済みかどうか。 */
export function isFullyWatched(stats: Stats): boolean {
  return stats.total > 0 && stats.watched === stats.total;
}

function trimSep(p: string): string {
  return p.replace(/[\\/]+$/, '');
}

function normalize(p: string): string {
  return p.replace(/\//g, SEP);
}

function lastSegment(p: string): string {
  const t = trimSep(normalize(p));
  const i = t.lastIndexOf(SEP);
  return i < 0 ? t : t.slice(i + 1) || t;
}

function newNode(id: string, name: string, parent: FolderNode | null, label: string = name): FolderNode {
  return { id, name, label, parent, children: [], videos: [], stats: emptyStats() };
}

/** パスの先頭のドライブ('D:')またはネットワーク共有('\\NAS\share')。無ければ空文字。 */
function driveOf(p: string): string {
  const unc = /^\\\\[^\\]+\\[^\\]+/.exec(p);
  if (unc) return unc[0];
  const drive = /^[A-Za-z]:/.exec(p);
  return drive ? drive[0].toUpperCase() : '';
}

/** ルートの大文字小文字を区別しないキー(正規化したパスの小文字)。Tree.byId のキーと同じ。 */
export function rootKey(p: string): string {
  return trimSep(normalize(p)).toLowerCase();
}

/**
 * ルートごとの表示名を決める。キーは rootKey。
 *  1. 名前を付けていれば、その名前。
 *  2. 付けていなければフォルダ名。同名のルートが他にあるときだけ、ドライブを添える('Anime (D:)')。
 *  3. ドライブも同じなら、手前の親フォルダ名を、見分けがつくまで1つずつ足す('Anime (D:\動画)')。
 * 名前を付けたルートは、そのまま表示する(重なっていても、付けた名前を勝手に変えない)。
 */
export function rootLabels(roots: readonly string[], names: Readonly<Record<string, string>> = {}): Map<string, string> {
  const custom = new Map<string, string>();
  for (const [p, n] of Object.entries(names)) {
    const t = typeof n === 'string' ? n.trim() : '';
    if (t) custom.set(rootKey(p), t);
  }

  interface Entry {
    key: string;
    base: string;
    drive: string;
    /** ドライブとフォルダ名の間にある、親フォルダ名(上位から順)。 */
    parents: string[];
    auto: boolean;
  }
  const entries = new Map<string, Entry>();
  for (const r of roots) {
    const id = trimSep(normalize(r));
    const key = id.toLowerCase();
    if (id === '' || entries.has(key)) continue;
    const drive = driveOf(id);
    const parents = id.slice(drive.length).split(SEP).filter((s) => s !== '');
    parents.pop(); // 最後はフォルダ自身
    const named = custom.get(key);
    entries.set(key, { key, base: named ?? lastSegment(id), drive, parents, auto: named === undefined });
  }

  const labels = new Map<string, string>();
  const groups = new Map<string, Entry[]>();
  for (const e of entries.values()) {
    const g = e.base.toLowerCase();
    groups.set(g, [...(groups.get(g) ?? []), e]);
  }

  for (const group of groups.values()) {
    // 名前を付けたルートと、重なっていないルートは、そのまま。
    const pending = group.length > 1 ? group.filter((e) => e.auto) : [];
    for (const e of group) if (!pending.includes(e)) labels.set(e.key, e.base);
    if (pending.length === 0) continue;

    const taken = new Set(group.filter((e) => !e.auto).map((e) => e.base.toLowerCase()));
    const deepest = Math.max(...pending.map((e) => e.parents.length));
    const suffixAt = (e: Entry, level: number): string => {
      if (level === 0) return e.drive;
      const n = Math.min(level, e.parents.length);
      const cut = n < e.parents.length ? '…' + SEP : '';
      const chain = n === 0 ? '' : cut + e.parents.slice(-n).join(SEP);
      return e.drive + SEP + chain;
    };
    const labelAt = (e: Entry, level: number): string => {
      const s = suffixAt(e, level);
      return s ? `${e.base} (${s})` : e.base;
    };

    // 見分けがついたルートから確定し、まだ重なっているものだけ、親フォルダを1つ足して試す。
    let rest = pending;
    for (let level = 0; rest.length > 0; level++) {
      const count = new Map<string, number>();
      for (const e of rest) {
        const lower = labelAt(e, level).toLowerCase();
        count.set(lower, (count.get(lower) ?? 0) + 1);
      }
      const last = level >= deepest; // これ以上は足せない(親フォルダを全部含んだ形で確定する)
      const next: Entry[] = [];
      for (const e of rest) {
        const l = labelAt(e, level);
        const lower = l.toLowerCase();
        if (last || (count.get(lower) === 1 && !taken.has(lower))) {
          labels.set(e.key, l);
          taken.add(lower);
        } else {
          next.push(e);
        }
      }
      rest = next;
    }
  }
  return labels;
}

function ts(iso: string): number {
  const t = Date.parse(iso);
  return Number.isNaN(t) ? 0 : t;
}

/**
 * 動画のパスと登録フォルダからフォルダの階層を作る。
 * Windows のパスは大文字小文字を区別しないので、ルートの判定は小文字化して行う。
 * どのルートにも属さない動画(登録を外した直後など)は「その他」にまとめる。
 * names は、登録フォルダに付けた名前({フルパス: 名前})。ルートの表示名(label)を決めるのに使う。
 */
export function buildTree(videos: readonly Video[], roots: readonly string[], names: Readonly<Record<string, string>> = {}): Tree {
  const byId = new Map<string, FolderNode>();
  const rootNodes: FolderNode[] = [];

  const rootInfos = [...new Set(roots.map((r) => trimSep(normalize(r))).filter((r) => r !== ''))]
    .sort((a, b) => b.length - a.length) // 最長一致で判定する
    .map((r) => ({ id: r, lower: r.toLowerCase() }));
  const labels = rootLabels(roots, names);

  // byId のキーは小文字化したパス(Windows は大文字小文字を区別しないため)。
  const ensureRoot = (id: string, name: string): FolderNode => {
    let n = byId.get(id.toLowerCase());
    if (!n) {
      n = newNode(id, name, null, labels.get(id.toLowerCase()) ?? name);
      byId.set(id.toLowerCase(), n);
      rootNodes.push(n);
    }
    return n;
  };
  for (const r of [...rootInfos].reverse()) ensureRoot(r.id, lastSegment(r.id));

  for (const v of videos) {
    const path = normalize(v.path);
    const lower = path.toLowerCase();
    const root = rootInfos.find((r) => lower.startsWith(r.lower + SEP));

    let node: FolderNode;
    let rel: string[];
    if (root) {
      node = ensureRoot(root.id, lastSegment(root.id));
      rel = path.slice(root.id.length + 1).split(SEP);
    } else {
      node = ensureRoot(' other', t('folder.other'));
      rel = path.split(SEP);
    }
    // 最後の要素はファイル名。手前が階層。
    for (let i = 0; i < rel.length - 1; i++) {
      const seg = rel[i];
      const id = node.id + SEP + seg;
      let child = byId.get(id.toLowerCase());
      if (!child) {
        child = newNode(id, seg, node);
        byId.set(id.toLowerCase(), child);
        node.children.push(child);
      }
      node = child;
    }
    node.videos.push(v);
  }

  for (const r of rootNodes) aggregate(r);

  let top: FolderNode;
  if (rootNodes.length === 1) {
    top = rootNodes[0];
  } else {
    top = newNode('', '', null);
    for (const r of rootNodes) {
      r.parent = top;
      top.children.push(r);
    }
    aggregate(top);
  }
  return { top, byId };
}

function aggregate(n: FolderNode): Stats {
  const s = emptyStats();
  for (const v of n.videos) {
    s.total++;
    const st = statusOf(v);
    if (st === 0) s.unwatched++;
    else if (st === 1) s.inProgress++;
    else s.watched++;
    s.sizeBytes += v.sizeBytes;
    s.durationMs += v.durationMs;
    s.latestModifiedMs = Math.max(s.latestModifiedMs, ts(v.modifiedAt));
    s.latestPlayedMs = Math.max(s.latestPlayedMs, ts(v.lastPlayedAt));
  }
  for (const c of n.children) {
    const cs = aggregate(c);
    s.total += cs.total;
    s.unwatched += cs.unwatched;
    s.inProgress += cs.inProgress;
    s.watched += cs.watched;
    s.sizeBytes += cs.sizeBytes;
    s.durationMs += cs.durationMs;
    s.latestModifiedMs = Math.max(s.latestModifiedMs, cs.latestModifiedMs);
    s.latestPlayedMs = Math.max(s.latestPlayedMs, cs.latestPlayedMs);
  }
  n.stats = s;
  return s;
}

/** フィルタを適用したときのサブツリーの動画数。 */
export function countFor(n: FolderNode, filter: StatusFilter): number {
  switch (filter) {
    case 'all':
      return n.stats.total;
    case 'unwatched':
      return n.stats.unwatched;
    case 'inProgress':
      return n.stats.inProgress;
    case 'watched':
      return n.stats.watched;
  }
}

export function matchesFilter(v: Video, filter: StatusFilter): boolean {
  if (filter === 'all') return true;
  const st = statusOf(v);
  return (filter === 'unwatched' && st === 0) || (filter === 'inProgress' && st === 1) || (filter === 'watched' && st === 2);
}

/** id(フルパス)からノードを引く。空文字は起点。見つからなければ起点。 */
export function findNode(tree: Tree, id: string | null): FolderNode {
  if (!id) return tree.top;
  return tree.byId.get(id.toLowerCase()) ?? tree.top;
}

/**
 * 動画 path が入っているフォルダのノード(見つからなければ undefined)。検索結果などの平らな一覧から、
 * その動画のフォルダへ移動するのに使う。登録フォルダの外の動画(「その他」)は、パスのままでは引けないので、
 * 全フォルダから、その動画を持つものを探す。
 */
export function folderNodeOf(tree: Tree, path: string): FolderNode | undefined {
  const i = Math.max(path.lastIndexOf('\\'), path.lastIndexOf('/'));
  const direct = i < 0 ? undefined : tree.byId.get(rootKey(path.slice(0, i)));
  if (direct?.videos.some((v) => v.path === path)) return direct;
  return foldersWithVideos(tree).find((n) => n.videos.some((v) => v.path === path));
}

/** 起点から n までのパンくず(起点を含む)。 */
export function breadcrumb(n: FolderNode): FolderNode[] {
  const out: FolderNode[] = [];
  for (let cur: FolderNode | null = n; cur; cur = cur.parent) out.unshift(cur);
  return out;
}

/** n 配下(再帰)の全動画。 */
export function collectVideos(n: FolderNode, into: Video[] = []): Video[] {
  into.push(...n.videos);
  for (const c of n.children) collectVideos(c, into);
  return into;
}

/** 動画が直下に1つ以上あるフォルダを、すべて平らに並べる(「すべてのフォルダ」表示用)。 */
export function foldersWithVideos(tree: Tree): FolderNode[] {
  const out: FolderNode[] = [];
  const walk = (n: FolderNode) => {
    if (n.videos.length > 0) out.push(n);
    n.children.forEach(walk);
  };
  walk(tree.top);
  return out;
}
