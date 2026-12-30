import { describe, expect, it } from 'vitest';
import {
  baseName,
  displayTitle,
  extension,
  formatDateTime,
  formatDuration,
  formatFps,
  formatResolution,
  formatSize,
  isNew,
  livePositionLabel,
  MIN_RESUME_MS,
  NEW_WITHIN_DAYS,
  resumeLabel,
  statusOf,
  watchedPositionPercent,
  watchInfo,
  withLivePosition,
} from './format';
import { computeListing } from './listing';
import { compareVideos } from './sort';
import { breadcrumb, buildTree, collectVideos, countFor, findNode, folderNodeOf, foldersWithVideos, rootKey, rootLabels } from './tree';
import type { Video } from './types';
import { defaultViewSettings, parseViewSettings, serializeViewSettings, type ViewSettings } from './viewSettings';

function vid(path: string, o: Partial<Video> = {}): Video {
  return {
    path,
    watched: false,
    lastPlayedAt: '',
    lastPositionMs: 0,
    addedAt: '2026-01-01T00:00:00Z',
    sizeBytes: 0,
    modifiedAt: '',
    durationMs: 0,
    width: 0,
    height: 0,
    fps: 0,
    probed: false,
    ...o,
  };
}

const ROOT = 'X:\\動画';
const videos: Video[] = [
  vid('X:\\動画\\2025\\25Q2\\ホテル\\第10話.mkv', { sizeBytes: 300, durationMs: 1_380_000, modifiedAt: '2026-03-01T00:00:00Z' }),
  vid('X:\\動画\\2025\\25Q2\\ホテル\\第2話.mkv', { sizeBytes: 200, durationMs: 1_380_000, watched: true, modifiedAt: '2026-02-01T00:00:00Z' }),
  vid('X:\\動画\\2025\\25Q2\\ホテル\\第1話.mkv', { sizeBytes: 100, lastPositionMs: 60_000, lastPlayedAt: '2026-09-01T10:00:00Z' }),
  vid('X:\\動画\\2025\\25Q3\\別作品\\a.mp4', { sizeBytes: 50 }),
  vid('X:\\動画\\2020\\b.mp4'),
  vid('x:\\動画\\直下.mp4'), // 大文字小文字違いでも同じルートに入る
];

const view = (o: Partial<ViewSettings> = {}): ViewSettings => ({ ...defaultViewSettings(), ...o });

describe('format', () => {
  it('formatDuration', () => {
    expect(formatDuration(0)).toBe('');
    expect(formatDuration(-5)).toBe('');
    expect(formatDuration(59_000)).toBe('0:59');
    expect(formatDuration(1_380_000)).toBe('23:00');
    expect(formatDuration(3_723_000)).toBe('1:02:03');
    expect(formatDuration(Number.NaN)).toBe('');
  });
  it('livePositionLabel', () => {
    expect(livePositionLabel(10_000, 1_440_000)).toBe('00:10 / 24:00');
    expect(livePositionLabel(0, 65_000)).toBe('00:00 / 01:05');
    expect(livePositionLabel(3_723_000, 7_384_000)).toBe('1:02:03 / 2:03:04');
    expect(livePositionLabel(5_000, 0)).toBe('00:05'); // 長さが不明なら位置だけ
  });
  it('formatSize', () => {
    expect(formatSize(0)).toBe('');
    expect(formatSize(512)).toBe('512 B');
    expect(formatSize(1536)).toBe('1.5 KB');
    expect(formatSize(1_500_000_000)).toBe('1.4 GB');
  });
  it('formatResolution / formatFps', () => {
    expect(formatResolution(1920, 1080)).toBe('1080p');
    expect(formatResolution(1000, 500)).toBe('1000×500');
    expect(formatResolution(0, 0)).toBe('');
    expect(formatFps(24)).toBe('24 fps');
    expect(formatFps(23.98)).toBe('23.98 fps');
    expect(formatFps(0)).toBe('');
    // 小数第2位が 00 に丸まる非整数値でも、小数点が残らないこと(24. のような表示にならない)。
    expect(formatFps(24.001)).toBe('24 fps');
  });
  it('formatDateTime handles empty and invalid input', () => {
    expect(formatDateTime('')).toBe('');
    expect(formatDateTime('not a date')).toBe('');
    expect(formatDateTime('2026-09-12T08:12:34.1234567Z')).toMatch(/^2026\/09\/12 \d\d:\d\d$/);
  });
  it('path helpers', () => {
    expect(baseName('X:\\a\\b\\c.mkv')).toBe('c.mkv');
    expect(baseName('c.mkv')).toBe('c.mkv');
    expect(extension('X:\\a\\C.MKV')).toBe('mkv');
    expect(extension('X:\\a\\.hidden')).toBe('');
  });
  it('watchInfo: 未視聴 / 途中(割合) / 視聴済み', () => {
    const H = 3_600_000; // 1 時間の動画
    expect(watchInfo({ watched: false, lastPositionMs: 0, durationMs: H })).toEqual({ kind: 'unwatched', label: '未視聴', shortLabel: '', percent: 0 });
    expect(watchInfo({ watched: false, lastPositionMs: H / 2, durationMs: H })).toEqual({
      kind: 'inProgress',
      label: '途中 50%',
      shortLabel: '50%',
      percent: 50,
    });
    // 長さが未取得のときは割合を出さない。
    expect(watchInfo({ watched: false, lastPositionMs: 90_000, durationMs: 0 })).toEqual({
      kind: 'inProgress',
      label: '途中',
      shortLabel: '',
      percent: 0,
    });
    // 端の値: 0.1% は 1%、99.9% は 99% に丸める(0% / 100% は「途中」と呼べないため)。
    expect(watchInfo({ watched: false, lastPositionMs: MIN_RESUME_MS, durationMs: 100 * H }).percent).toBe(1);
    expect(watchInfo({ watched: false, lastPositionMs: H - 1000, durationMs: H }).percent).toBe(99);
    // 視聴済みは、位置が残っていても視聴済み。
    expect(watchInfo({ watched: true, lastPositionMs: 90_000, durationMs: H })).toEqual({
      kind: 'watched',
      label: '視聴済み',
      shortLabel: '',
      percent: 100,
    });
  });
  it('watchedPositionPercent: 視聴済みでも、実際に見た位置の割合をサムネイル表示用に返す', () => {
    const H = 3_600_000;
    // 視聴済みで、最後まで見た(位置が長さちょうど)。
    expect(watchedPositionPercent({ watched: true, lastPositionMs: H, durationMs: H })).toBe(100);
    // 手動で視聴済みにしただけ(位置が無い)なら 0(表示しない)。
    expect(watchedPositionPercent({ watched: true, lastPositionMs: 0, durationMs: H })).toBe(0);
    // 長さが未取得なら 0。
    expect(watchedPositionPercent({ watched: true, lastPositionMs: 90_000, durationMs: 0 })).toBe(0);
    // 視聴済みでなければ、位置があっても 0(watchInfo 側の「途中」表示に任せる)。
    expect(watchedPositionPercent({ watched: false, lastPositionMs: H / 2, durationMs: H })).toBe(0);
  });
  it('途中の閾値: 再開できない短い位置(5 秒未満)は「途中」にしない', () => {
    // Go 側の再開の閾値(player.MinResumeMs)と同じ 5 秒。ちょうど 5 秒から途中。
    expect(MIN_RESUME_MS).toBe(5_000);
    expect(watchInfo({ watched: false, lastPositionMs: MIN_RESUME_MS - 1, durationMs: 1_000_000 }).kind).toBe('unwatched');
    expect(watchInfo({ watched: false, lastPositionMs: MIN_RESUME_MS, durationMs: 1_000_000 }).kind).toBe('inProgress');
    expect(statusOf({ watched: false, lastPositionMs: 1 })).toBe(0);
    expect(statusOf({ watched: false, lastPositionMs: MIN_RESUME_MS - 1 })).toBe(0);
    expect(statusOf({ watched: false, lastPositionMs: MIN_RESUME_MS })).toBe(1);
    expect(resumeLabel({ watched: false, lastPositionMs: MIN_RESUME_MS - 1 })).toBe('');
    expect(resumeLabel({ watched: false, lastPositionMs: MIN_RESUME_MS })).toBe('続きから 0:05');
  });

  it('withLivePosition: 再生中の動画だけ、位置を上書きする(一覧本体には触れない、新しいオブジェクトを返す)', () => {
    const v = { path: 'a.mkv', lastPositionMs: 1000, watched: false };
    const other = withLivePosition(v, { path: 'b.mkv', positionMs: 9999, durationMs: 0 });
    expect(other).toBe(v); // 別の動画の live なので、そのまま(同じ参照)

    const overridden = withLivePosition(v, { path: 'a.mkv', positionMs: 5000, durationMs: 0 });
    expect(overridden).not.toBe(v); // 上書きした新しいオブジェクト
    expect(overridden).toEqual({ path: 'a.mkv', lastPositionMs: 5000, watched: false });
    expect(v.lastPositionMs).toBe(1000); // 元のオブジェクトは変えない

    expect(withLivePosition(v, null)).toBe(v); // live が無ければ、そのまま
  });
  it('statusOf / resumeLabel', () => {
    expect(statusOf({ watched: false, lastPositionMs: 0 })).toBe(0);
    expect(statusOf({ watched: false, lastPositionMs: 12_000 })).toBe(1);
    expect(statusOf({ watched: true, lastPositionMs: 5 })).toBe(2);
    expect(resumeLabel({ watched: false, lastPositionMs: 90_000 })).toBe('続きから 1:30');
    expect(resumeLabel({ watched: true, lastPositionMs: 90_000 })).toBe('');
  });
  it('isNew: 未視聴で、更新日時が NEW_WITHIN_DAYS 日以内のものだけ', () => {
    const DAY = 24 * 60 * 60 * 1000;
    const now = Date.parse('2026-09-21T00:00:00Z');
    const ago = (days: number) => new Date(now - days * DAY).toISOString();
    const v = (o: { watched?: boolean; lastPositionMs?: number; modifiedAt: string }) => ({ watched: false, lastPositionMs: 0, ...o });

    expect(NEW_WITHIN_DAYS).toBe(14);
    expect(isNew(v({ modifiedAt: ago(0) }), now)).toBe(true);
    expect(isNew(v({ modifiedAt: ago(NEW_WITHIN_DAYS) }), now)).toBe(true); // ちょうど期間の終わりは含む
    expect(isNew(v({ modifiedAt: ago(NEW_WITHIN_DAYS + 1) }), now)).toBe(false);
    expect(isNew(v({ modifiedAt: ago(-1) }), now)).toBe(true); // 時計ずれで未来でも新着
    // 期間内でも、視聴済み・途中は NEW ではない。
    expect(isNew(v({ modifiedAt: ago(1), watched: true }), now)).toBe(false);
    expect(isNew(v({ modifiedAt: ago(1), lastPositionMs: 60_000 }), now)).toBe(false);
    // 5 秒未満の位置は「見ていない」扱いなので、NEW のまま。
    expect(isNew(v({ modifiedAt: ago(1), lastPositionMs: 1_000 }), now)).toBe(true);
    // 更新日時が不明・不正なものは NEW にしない(初回スキャンで全件が NEW になるのを避ける)。
    expect(isNew(v({ modifiedAt: '' }), now)).toBe(false);
    expect(isNew(v({ modifiedAt: 'not a date' }), now)).toBe(false);
  });
});

describe('displayTitle', () => {
  it('拡張子を付ける・除く', () => {
    expect(displayTitle('X:\\動画\\第1話.mkv', true)).toBe('第1話.mkv');
    expect(displayTitle('X:\\動画\\第1話.mkv', false)).toBe('第1話');
    // 最後のドットだけを拡張子とみなす。ドット始まりの名前・拡張子なしは、そのまま。
    expect(displayTitle('X:\\a.b.c.mp4', false)).toBe('a.b.c');
    expect(displayTitle('X:\\.hidden', false)).toBe('.hidden');
    expect(displayTitle('X:\\noext', false)).toBe('noext');
  });
});

describe('sort', () => {
  it('title は自然順(第2話 < 第10話)', () => {
    const s = [...videos].sort(compareVideos('title', false));
    const names = s.map((v) => baseName(v.path));
    expect(names.indexOf('第1話.mkv')).toBeLessThan(names.indexOf('第2話.mkv'));
    expect(names.indexOf('第2話.mkv')).toBeLessThan(names.indexOf('第10話.mkv'));
  });
  it('unknown は昇順でも降順でも末尾', () => {
    const list = [vid('a', { durationMs: 0 }), vid('b', { durationMs: 100 }), vid('c', { durationMs: 50 })];
    expect([...list].sort(compareVideos('duration', false)).map((v) => v.path)).toEqual(['c', 'b', 'a']);
    expect([...list].sort(compareVideos('duration', true)).map((v) => v.path)).toEqual(['b', 'c', 'a']);
  });
  it('廃止した並べ替え(パス・種類・フレームレート・ステータス)が保存されていたら、タイトルに戻す', () => {
    for (const k of ['path', 'type', 'fps', 'status']) {
      expect(parseViewSettings(JSON.stringify({ sortKey: k })).sortKey).toBe('title');
    }
  });
  it('lastPlayed の降順は新しい順、履歴なしは末尾', () => {
    const list = [vid('old', { lastPlayedAt: '2026-01-01T00:00:00Z' }), vid('none'), vid('new', { lastPlayedAt: '2026-09-01T00:00:00Z' })];
    expect([...list].sort(compareVideos('lastPlayed', true)).map((v) => v.path)).toEqual(['new', 'old', 'none']);
  });
});

describe('tree', () => {
  const tree = buildTree(videos, [ROOT]);

  it('ルートが1つなら、そのルートが起点(名前は最後の要素)', () => {
    expect(tree.top.id).toBe(ROOT);
    expect(tree.top.name).toBe('動画');
    expect(tree.top.stats.total).toBe(6);
    expect(tree.top.videos.map((v) => baseName(v.path))).toEqual(['直下.mp4']);
  });
  it('階層と集計', () => {
    const y2025 = findNode(tree, 'X:\\動画\\2025');
    expect(y2025.children.map((c) => c.name).sort()).toEqual(['25Q2', '25Q3']);
    expect(y2025.stats.total).toBe(4);
    const hotel = findNode(tree, 'x:\\動画\\2025\\25q2\\ホテル'); // 大文字小文字を区別しない
    expect(hotel.videos).toHaveLength(3);
    expect(hotel.stats.unwatched).toBe(1);
    expect(hotel.stats.inProgress).toBe(1);
    expect(hotel.stats.watched).toBe(1);
    expect(hotel.stats.sizeBytes).toBe(600);
    expect(countFor(hotel, 'watched')).toBe(1);
  });
  it('パンくずと再帰収集', () => {
    const hotel = findNode(tree, 'X:\\動画\\2025\\25Q2\\ホテル');
    expect(breadcrumb(hotel).map((n) => n.name)).toEqual(['動画', '2025', '25Q2', 'ホテル']);
    expect(collectVideos(tree.top)).toHaveLength(6);
    expect(foldersWithVideos(tree).map((n) => n.name).sort()).toEqual(['2020', '動画', '別作品', 'ホテル'].sort());
  });
  it('存在しない id は起点に戻る', () => {
    expect(findNode(tree, 'X:\\no\\such')).toBe(tree.top);
    expect(findNode(tree, null)).toBe(tree.top);
  });
  it('ルートが複数なら仮想の起点にルートが並ぶ', () => {
    const t = buildTree([vid('A:\\x\\1.mp4'), vid('B:\\y\\2.mp4')], ['A:\\x', 'B:\\y']);
    expect(t.top.id).toBe('');
    expect(t.top.children.map((c) => c.name).sort()).toEqual(['x', 'y']);
    expect(t.top.stats.total).toBe(2);
  });
  it('どのルートにも属さない動画は「その他」に入る', () => {
    const t = buildTree([vid('Z:\\lost\\1.mp4'), vid('A:\\x\\2.mp4')], ['A:\\x']);
    expect(t.top.children.map((c) => c.name).sort()).toEqual(['x', 'その他'].sort());
  });
  it('末尾の区切りやスラッシュ区切りのルートも扱える', () => {
    const t = buildTree([vid('D:\\v\\a\\1.mp4')], ['D:/v/']);
    expect(t.top.name).toBe('v');
    expect(t.top.children[0].name).toBe('a');
  });
});

describe('ルートの表示名(同名のライブラリを見分ける)', () => {
  const labelsOf = (roots: string[], names: Record<string, string> = {}) => {
    const labels = rootLabels(roots, names);
    return roots.map((r) => labels.get(rootKey(r)));
  };

  it('同名が無ければ、フォルダ名のまま(ドライブは出さない)', () => {
    expect(labelsOf(['D:\\動画', 'E:\\アニメ'])).toEqual(['動画', 'アニメ']);
  });
  it('同名ならドライブを添える', () => {
    expect(labelsOf(['D:\\a\\Anime', 'E:\\b\\Anime'])).toEqual(['Anime (D:)', 'Anime (E:)']);
  });
  it('ドライブ文字は大文字で出す', () => {
    expect(labelsOf(['d:\\a\\Anime', 'e:\\b\\Anime'])).toEqual(['Anime (D:)', 'Anime (E:)']);
  });
  it('ドライブも同じなら、親フォルダ名を足す', () => {
    expect(labelsOf(['D:\\動画\\Anime', 'D:\\backup\\Anime'])).toEqual(['Anime (D:\\動画)', 'Anime (D:\\backup)']);
  });
  it('見分けがつくルートはドライブだけで確定し、重なったものだけ親を足す', () => {
    expect(labelsOf(['D:\\a\\Anime', 'E:\\b\\Anime', 'E:\\c\\Anime'])).toEqual(['Anime (D:)', 'Anime (E:\\b)', 'Anime (E:\\c)']);
  });
  it('親が深いときは、直前の親から足し、途中を「…」で省略する', () => {
    expect(labelsOf(['D:\\x\\p\\Anime', 'D:\\y\\q\\Anime'])).toEqual(['Anime (D:\\…\\p)', 'Anime (D:\\…\\q)']);
  });
  it('直前の親も同じなら、さらに上の親まで足す', () => {
    expect(labelsOf(['D:\\x\\p\\Anime', 'D:\\y\\p\\Anime'])).toEqual(['Anime (D:\\x\\p)', 'Anime (D:\\y\\p)']);
  });
  it('ドライブ直下のルートと、その下のルートも見分けられる', () => {
    expect(labelsOf(['D:\\Anime', 'D:\\a\\Anime'])).toEqual(['Anime (D:\\)', 'Anime (D:\\a)']);
  });
  it('ネットワーク共有は共有名を添える', () => {
    expect(labelsOf(['\\\\NAS\\video\\Anime', 'D:\\Anime'])).toEqual(['Anime (\\\\NAS\\video)', 'Anime (D:)']);
  });
  it('大文字小文字だけ違う名前も同名として扱う', () => {
    expect(labelsOf(['D:\\a\\anime', 'E:\\b\\ANIME'])).toEqual(['anime (D:)', 'ANIME (E:)']);
  });
  it('付けた名前があれば、それをそのまま表示する', () => {
    // 片方に名前を付ければ、もう片方は重ならなくなるので、ドライブは添えない。
    expect(labelsOf(['D:\\a\\Anime', 'E:\\b\\Anime'], { 'D:\\a\\Anime': '録画' })).toEqual(['録画', 'Anime']);
  });
  it('付けた名前が他のフォルダ名と同じなら、名前の無い方に添える', () => {
    expect(labelsOf(['D:\\a\\Movie', 'E:\\b\\Anime'], { 'D:\\a\\Movie': 'Anime' })).toEqual(['Anime', 'Anime (E:)']);
  });
  it('付けた名前の前後の空白は無視し、空白だけなら付けていない扱い', () => {
    expect(labelsOf(['D:\\a\\X', 'E:\\b\\Y'], { 'D:\\a\\X': '  録画  ', 'E:\\b\\Y': '   ' })).toEqual(['録画', 'Y']);
  });
  it('名前のキーは、大文字小文字・区切り・末尾の区切りが違っても一致する', () => {
    expect(labelsOf(['D:\\a\\X'], { 'd:/a/x/': '録画' })).toEqual(['録画']);
  });
  it('同じルートを重複して渡しても、同名扱いにならない', () => {
    expect(labelsOf(['D:\\a\\X', 'd:/a/x/'])).toEqual(['X', 'X']);
  });

  it('buildTree: ルートが複数でも、ノードの name は変わらず label だけが変わる', () => {
    const t = buildTree(
      [vid('D:\\a\\Anime\\1.mp4'), vid('E:\\b\\Anime\\2.mp4')],
      ['D:\\a\\Anime', 'E:\\b\\Anime'],
      { 'E:\\b\\Anime': '外付け' },
    );
    const kids = t.top.children;
    expect(kids.map((c) => c.name)).toEqual(['Anime', 'Anime']);
    expect(kids.map((c) => c.label).sort()).toEqual(['Anime', '外付け'].sort());
    expect(t.top.label).toBe('');
  });
  it('buildTree: 名前を付けていない同名のルートには、ドライブが付く', () => {
    const t = buildTree([vid('D:\\a\\Anime\\1.mp4'), vid('E:\\b\\Anime\\2.mp4')], ['D:\\a\\Anime', 'E:\\b\\Anime']);
    expect(t.top.children.map((c) => c.label).sort()).toEqual(['Anime (D:)', 'Anime (E:)']);
    expect(findNode(t, 'e:\\b\\anime').label).toBe('Anime (E:)');
  });
  it('buildTree: ルート以外のフォルダの label は name と同じ', () => {
    const t = buildTree([vid('D:\\v\\a\\1.mp4')], ['D:\\v'], { 'D:\\v': '動画庫' });
    expect(t.top.label).toBe('動画庫');
    expect(t.top.children[0].label).toBe('a');
  });
  it('computeListing: 画面のタイトルとパンくずは label を使う', () => {
    const t = buildTree([vid('D:\\v\\a\\1.mp4')], ['D:\\v'], { 'D:\\v': '動画庫' });
    const l = computeListing({ tree: t, view: view({ display: 'folders' }), filter: 'all', search: '', currentId: null });
    expect(l.title).toBe('動画庫');
    expect(l.crumbs.map((n) => n.label)).toEqual(['動画庫']);
  });
  it('ルートが複数のときの最上位は「ホーム」と表示する', () => {
    const t = buildTree([vid('D:\\a\\1.mp4'), vid('E:\\b\\2.mp4')], ['D:\\a', 'E:\\b']);
    const l = computeListing({ tree: t, view: view({ display: 'folders' }), filter: 'all', search: '', currentId: null });
    expect(l.title).toBe('ホーム');
  });
  it('computeListing: フォルダの名前順は label で並べる', () => {
    const t = buildTree(
      [vid('D:\\a\\Anime\\1.mp4'), vid('E:\\b\\Anime\\2.mp4')],
      ['D:\\a\\Anime', 'E:\\b\\Anime'],
      { 'D:\\a\\Anime': 'ん最後', 'E:\\b\\Anime': 'あ最初' },
    );
    const l = computeListing({ tree: t, view: view({ display: 'folders', sortKey: 'title', sortDesc: false }), filter: 'all', search: '', currentId: null });
    expect(l.rows.map((r) => (r.kind === 'folder' ? r.node.label : ''))).toEqual(['あ最初', 'ん最後']);
  });
});

describe('folderNodeOf(動画のフォルダを引く)', () => {
  const t = buildTree(
    [vid('D:\\v\\直下.mp4'), vid('D:\\v\\a\\b\\深い.mp4'), vid('D:\\v\\a\\b\\同じ.mp4'), vid('Z:\\lost\\登録外.mp4')],
    ['D:\\v'],
  );
  it('ルート直下の動画は、ルートのノード', () => {
    expect(folderNodeOf(t, 'D:\\v\\直下.mp4')).toBe(t.byId.get('d:\\v'));
  });
  it('深い階層の動画は、その階層のノード(同じフォルダの動画は同じノード)', () => {
    const n = folderNodeOf(t, 'D:\\v\\a\\b\\深い.mp4');
    expect(n?.id).toBe('D:\\v\\a\\b');
    expect(n?.videos.map((v) => v.path).sort()).toEqual(['D:\\v\\a\\b\\同じ.mp4', 'D:\\v\\a\\b\\深い.mp4'].sort());
    expect(folderNodeOf(t, 'D:\\v\\a\\b\\同じ.mp4')).toBe(n);
  });
  it('大文字小文字・区切りの違うパスでも、同じノードを引ける(動画のパスは DB の表記のまま)', () => {
    const t2 = buildTree([vid('d:\\V\\A\\x.mp4')], ['D:\\v']);
    expect(folderNodeOf(t2, 'd:\\V\\A\\x.mp4')?.name).toBe('A');
  });
  it('登録フォルダの外の動画(「その他」にまとめられる)も、そのノードを返す', () => {
    const n = folderNodeOf(t, 'Z:\\lost\\登録外.mp4');
    expect(n?.videos.map((v) => v.path)).toEqual(['Z:\\lost\\登録外.mp4']);
  });
  it('一覧に無い動画・フォルダの無いパスは undefined', () => {
    expect(folderNodeOf(t, 'D:\\v\\a\\b\\無い.mp4')).toBeUndefined();
    expect(folderNodeOf(t, '名前だけ.mp4')).toBeUndefined();
  });
});

describe('listing', () => {
  const tree = buildTree(videos, [ROOT]);
  const list = (o: { v?: Partial<ViewSettings>; filter?: 'all' | 'unwatched' | 'inProgress' | 'watched'; search?: string; id?: string | null }) =>
    computeListing({ tree, view: view(o.v), filter: o.filter ?? 'all', search: o.search ?? '', currentId: o.id ?? null });

  it('階層表示: フォルダが先、次にファイル', () => {
    const l = list({});
    expect(l.title).toBe('動画');
    expect(l.canGoUp).toBe(false);
    expect(l.rows.map((r) => (r.kind === 'folder' ? `D:${r.node.name}` : `F:${baseName(r.video.path)}`))).toEqual(['D:2020', 'D:2025', 'F:直下.mp4']);
    const y = l.rows[1];
    expect(y.kind === 'folder' && y.subtitle).toBe('2 個のフォルダ');
  });
  it('階層表示: リーフのフォルダは動画数、canGoUp と crumbs', () => {
    const l = list({ id: 'X:\\動画\\2025\\25Q2\\ホテル' });
    expect(l.canGoUp).toBe(true);
    expect(l.crumbs.map((n) => n.name)).toEqual(['動画', '2025', '25Q2', 'ホテル']);
    expect(l.rows.map((r) => (r.kind === 'file' ? baseName(r.video.path) : ''))).toEqual(['第1話.mkv', '第2話.mkv', '第10話.mkv']);
    const parent = list({ id: 'X:\\動画\\2025\\25Q2' });
    const hotel = parent.rows[0];
    expect(hotel.kind === 'folder' && hotel.subtitle).toBe('3 個の動画');
  });
  it('フィルタ: 該当が無いフォルダは隠し、件数も絞られる', () => {
    const l = list({ filter: 'inProgress', id: 'X:\\動画\\2025' });
    expect(l.rows).toHaveLength(1); // 25Q2 のみ(25Q3 に途中はない)
    const r = l.rows[0];
    expect(r.kind === 'folder' && r.node.name).toBe('25Q2');
    expect(r.kind === 'folder' && r.count).toBe(1);
    expect(list({ filter: 'watched', id: 'X:\\動画\\2020' }).rows).toHaveLength(0);
  });
  it('検索: 階層表示では配下すべての該当ファイルを平らに出す', () => {
    const l = list({ search: '第1' });
    expect(l.rows.every((r) => r.kind === 'file')).toBe(true);
    expect(l.rows.map((r) => (r.kind === 'file' ? baseName(r.video.path) : ''))).toEqual(['第1話.mkv', '第10話.mkv']);
    expect(list({ search: 'なし' }).rows).toHaveLength(0);
  });
  it('検索: ファイル名に無くても、直下の親フォルダ名が一致すればヒットする', () => {
    const l = list({ search: 'ホテル' });
    expect(l.rows.map((r) => (r.kind === 'file' ? baseName(r.video.path) : ''))).toEqual(['第1話.mkv', '第2話.mkv', '第10話.mkv']);
  });
  it('検索: 親のさらに上(祖先フォルダ)の名前ではヒットしない', () => {
    expect(list({ search: '25Q2' }).rows).toHaveLength(0);
  });
  it('検索: スペース区切りは AND、- 付きは NOT', () => {
    const names = (search: string) => list({ search }).rows.map((r) => (r.kind === 'file' ? baseName(r.video.path) : ''));
    expect(names('ホテル 第1')).toEqual(['第1話.mkv', '第10話.mkv']);
    expect(names('ホテル 第1 -第10')).toEqual(['第1話.mkv']);
    expect(names('-ホテル').sort()).toEqual(['a.mp4', 'b.mp4', '直下.mp4']);
  });
  it('検索: 「-」だけでも検索中の表示になり、すべての動画が出る', () => {
    const l = list({ search: '-' });
    expect(l.rows.every((r) => r.kind === 'file')).toBe(true);
    expect(l.rows).toHaveLength(6);
  });
  it('ファイル表示: 全ファイル、並べ替えとフィルタ', () => {
    const l = list({ v: { display: 'files', sortKey: 'size', sortDesc: true } });
    expect(l.title).toBe('すべてのファイル');
    expect(l.rows).toHaveLength(6);
    expect(l.rows[0].kind === 'file' && baseName(l.rows[0].video.path)).toBe('第10話.mkv'); // 最大サイズ
    expect(list({ v: { display: 'files' }, filter: 'watched' }).rows).toHaveLength(1);
  });
  it('すべてのフォルダ: 動画を直接持つフォルダだけを平らに', () => {
    const l = list({ v: { display: 'allFolders' } });
    const names = l.rows.map((r) => (r.kind === 'folder' ? r.node.name : ''));
    expect([...names].sort()).toEqual(['2020', 'ホテル', '別作品', '動画'].sort());
    expect(names[0]).toBe('2020'); // 数字は自然順で先頭
    expect(l.title).toBe('すべてのフォルダ');
    expect(l.crumbs).toEqual([]);
    const hotel = l.rows.find((r) => r.kind === 'folder' && r.node.name === 'ホテル');
    expect(hotel && hotel.kind === 'folder' && hotel.subtitle).toBe('3 個の動画');
  });
  it('すべてのフォルダ: フォルダを開くとその直下の動画が出て、戻れる', () => {
    const l = list({ v: { display: 'allFolders' }, id: 'X:\\動画\\2025\\25Q2\\ホテル' });
    expect(l.canGoUp).toBe(true);
    expect(l.title).toBe('ホテル');
    expect(l.rows.every((r) => r.kind === 'file')).toBe(true);
    expect(l.rows).toHaveLength(3);
  });
  it('フォルダの並べ替え(最終再生の新しい順)', () => {
    const l = list({ v: { sortKey: 'lastPlayed', sortDesc: true }, id: 'X:\\動画\\2025\\25Q2' });
    expect(l.rows).toHaveLength(1);
    const l2 = list({ v: { sortKey: 'lastPlayed', sortDesc: true } });
    // 再生履歴があるのは 2025 配下のみ。履歴なしの 2020 は末尾。
    expect(l2.rows[0].kind === 'folder' && l2.rows[0].node.name).toBe('2025');
    expect(l2.rows[1].kind === 'folder' && l2.rows[1].node.name).toBe('2020');
  });
});

describe('ピン留めしたフォルダの並び', () => {
  const t = buildTree([vid('D:\\v\\a\\1.mp4'), vid('D:\\v\\b\\2.mp4'), vid('D:\\v\\c\\3.mp4')], ['D:\\v']);
  const names = (pinned: string[], o: Partial<ViewSettings> = {}, id: string | null = null) => {
    const l = computeListing({ tree: t, view: view({ pinnedFolders: pinned, ...o }), filter: 'all', search: '', currentId: id });
    return l.rows.map((r) => (r.kind === 'folder' ? `${r.pinned ? '*' : ''}${r.node.name}` : 'F'));
  };

  it('ピン留めが無ければ、並べ替えのまま(印も付かない)', () => {
    expect(names([])).toEqual(['a', 'b', 'c']);
  });
  it('ピン留めしたフォルダが先頭に出る', () => {
    expect(names(['D:\\v\\c'])).toEqual(['*c', 'a', 'b']);
  });
  it('降順でも、ピン留めが先頭(それ以外は降順)', () => {
    expect(names(['D:\\v\\a'], { sortDesc: true })).toEqual(['*a', 'c', 'b']);
  });
  it('複数のピン留めは、並べ替えの順で先頭に並ぶ', () => {
    expect(names(['D:\\v\\c', 'D:\\v\\b'])).toEqual(['*b', '*c', 'a']);
    expect(names(['D:\\v\\c', 'D:\\v\\b'], { sortDesc: true })).toEqual(['*c', '*b', 'a']);
  });
  it('大文字小文字・区切りの違いは同じフォルダとして扱う', () => {
    expect(names(['d:/V/C/'])).toEqual(['*c', 'a', 'b']);
  });
  it('存在しないフォルダのピン留めは、無視される(残るだけ)', () => {
    expect(names(['D:\\v\\zzz'])).toEqual(['a', 'b', 'c']);
  });
  it('ファイルは常にフォルダの後ろで、ピン留めの影響を受けない', () => {
    const t2 = buildTree([vid('D:\\v\\a\\1.mp4'), vid('D:\\v\\b\\2.mp4'), vid('D:\\v\\z.mp4')], ['D:\\v']);
    const l = computeListing({ tree: t2, view: view({ pinnedFolders: ['D:\\v\\b'] }), filter: 'all', search: '', currentId: null });
    expect(l.rows.map((r) => (r.kind === 'folder' ? r.node.name : 'F'))).toEqual(['b', 'a', 'F']);
  });
  it('「すべてのフォルダ」表示でも、ピン留めが先頭', () => {
    expect(names(['D:\\v\\c'], { display: 'allFolders' })).toEqual(['*c', 'a', 'b']);
  });
  it('ホーム(ルートが複数)のルートフォルダも、ピン留めできる', () => {
    const t3 = buildTree([vid('D:\\a\\1.mp4'), vid('E:\\b\\2.mp4')], ['D:\\a', 'E:\\b']);
    const l = computeListing({ tree: t3, view: view({ pinnedFolders: ['E:\\b'] }), filter: 'all', search: '', currentId: null });
    expect(l.rows.map((r) => (r.kind === 'folder' ? `${r.pinned ? '*' : ''}${r.node.name}` : 'F'))).toEqual(['*b', 'a']);
  });
});

describe('viewSettings', () => {
  it('空・壊れた JSON は既定値', () => {
    expect(parseViewSettings('')).toEqual(defaultViewSettings());
    expect(parseViewSettings('{oops')).toEqual(defaultViewSettings());
    expect(parseViewSettings('null')).toEqual(defaultViewSettings());
    expect(parseViewSettings('[1,2]')).toEqual(defaultViewSettings());
  });
  it('往復できる', () => {
    const v = view({ display: 'files', layout: 'grid', sortKey: 'size', sortDesc: true });
    v.columns.path = true;
    v.columns.thumbDuration = false;
    v.columns.duration = true;
    v.columns.titleExtension = false;
    v.metaOrder = ['date', 'size', 'duration', 'resolution', 'fps', 'fileType'];
    expect(parseViewSettings(serializeViewSettings(v))).toEqual(v);
  });
  it('補足の行の並び順: 不正な値・重複は除き、足りない項目は既定の順で末尾に足す', () => {
    const order = (metaOrder: unknown) => parseViewSettings(JSON.stringify({ metaOrder })).metaOrder;
    expect(order(undefined)).toEqual(['duration', 'resolution', 'fps', 'size', 'fileType', 'date']);
    expect(order(['size', 'nope', 'size', 3, 'date'])).toEqual(['size', 'date', 'duration', 'resolution', 'fps', 'fileType']);
  });
  it('以前の形式(extension・durationOnThumb)は、同じ見た目になるよう読み替える', () => {
    const cols = (c: Record<string, boolean>, durationOnThumb?: boolean) =>
      parseViewSettings(JSON.stringify({ columns: c, durationOnThumb })).columns;
    // 長さもサムネイルの上の表示もオン → サムネイルの上にだけ出ていた。
    expect(cols({ thumbnail: true, duration: true }, true)).toMatchObject({ thumbDuration: true, duration: false });
    // サムネイルの上はオフ → 文字で出ていた。
    expect(cols({ thumbnail: true, duration: true }, false)).toMatchObject({ thumbDuration: false, duration: true });
    // サムネイルなし → 文字で出ていた。
    expect(cols({ thumbnail: false, duration: true }, true)).toMatchObject({ duration: true });
    // 長さオフ → どちらにも出ていなかった。
    expect(cols({ thumbnail: true, duration: false }, true)).toMatchObject({ thumbDuration: false, duration: false });
    // ファイルの拡張子(タイトルの下の MKV)→ ファイルの種類。タイトルの拡張子は今まで通り付ける。
    expect(cols({ extension: true })).toMatchObject({ fileType: true, titleExtension: true });
  });
  it('未知の値・型違い・欠けた項目は、その項目だけ既定値で補う', () => {
    const p = parseViewSettings(JSON.stringify({ display: 'nope', layout: 'grid', sortKey: 'size', sortDesc: 'yes', columns: { path: true, size: 'x' } }));
    expect(p.display).toBe('folders');
    expect(p.layout).toBe('grid');
    expect(p.sortKey).toBe('size');
    expect(p.sortDesc).toBe(false);
    expect(p.columns.path).toBe(true);
    expect(p.columns.size).toBe(false);
    expect(p.columns.thumbnail).toBe(true);
  });
});
