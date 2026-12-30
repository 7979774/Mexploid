import { describe, expect, it } from 'vitest';
import {
  addFavorite,
  addSavedSearch,
  clampSidebarWidth,
  findSavedSearch,
  folderKey,
  isFavorite,
  isPinned,
  moveFavorite,
  moveSavedSearch,
  normalizeCollapsed,
  normalizeFavorites,
  normalizeSavedSearches,
  removeFavorite,
  removeSavedSearch,
  renameSavedSearch,
  SIDEBAR_DEFAULT_WIDTH,
  SIDEBAR_MAX_WIDTH,
  SIDEBAR_MIN_WIDTH,
  toggleFavorite,
  togglePinned,
  toggleSection,
  type SavedSearch,
} from './sidebar';
import { cloneViewSettings, defaultViewSettings, parseViewSettings, serializeViewSettings } from './viewSettings';

describe('サイドバーの幅', () => {
  it('範囲に丸め、数値でなければ既定の幅', () => {
    expect(clampSidebarWidth(300)).toBe(300);
    expect(clampSidebarWidth(10)).toBe(SIDEBAR_MIN_WIDTH);
    expect(clampSidebarWidth(9999)).toBe(SIDEBAR_MAX_WIDTH);
    expect(clampSidebarWidth(250.6)).toBe(251);
    expect(clampSidebarWidth('300')).toBe(SIDEBAR_DEFAULT_WIDTH);
    expect(clampSidebarWidth(NaN)).toBe(SIDEBAR_DEFAULT_WIDTH);
    expect(clampSidebarWidth(undefined)).toBe(SIDEBAR_DEFAULT_WIDTH);
  });
});

describe('お気に入りフォルダ', () => {
  it('キーは大文字小文字・区切り・末尾の区切りを区別しない', () => {
    expect(folderKey('X:/動画/A/')).toBe(folderKey('x:\\動画\\a'));
  });
  it('正規化: 文字列以外・空・重複を除く(重複は最初のものを残す)', () => {
    expect(normalizeFavorites(['X:\\a', 5, '', null, 'x:\\A', 'X:\\b'])).toEqual(['X:\\a', 'X:\\b']);
    expect(normalizeFavorites('nope')).toEqual([]);
    expect(normalizeFavorites(undefined)).toEqual([]);
  });
  it('追加は末尾へ。重複・空は足さない', () => {
    const a = addFavorite([], 'X:\\a');
    expect(a).toEqual(['X:\\a']);
    expect(addFavorite(a, 'x:\\A')).toEqual(['X:\\a']);
    expect(addFavorite(a, '')).toEqual(['X:\\a']);
    expect(addFavorite(a, 'X:\\b')).toEqual(['X:\\a', 'X:\\b']);
  });
  it('解除・トグルは大文字小文字を区別しない。元の配列は変えない', () => {
    const list = ['X:\\a', 'X:\\b'];
    expect(removeFavorite(list, 'x:\\A')).toEqual(['X:\\b']);
    expect(list).toEqual(['X:\\a', 'X:\\b']);
    expect(isFavorite(list, 'X:/b/')).toBe(true);
    expect(toggleFavorite(list, 'X:\\a')).toEqual(['X:\\b']);
    expect(toggleFavorite(list, 'X:\\c')).toEqual(['X:\\a', 'X:\\b', 'X:\\c']);
  });
});

describe('保存した検索', () => {
  it('正規化: 不正な項目・重複を除き、名前が空ならキーワードにする', () => {
    const r = normalizeSavedSearches([
      { name: ' 第1話 ', keyword: ' 第1話 ' },
      { name: '', keyword: 'ホテル' },
      { keyword: 'HOTEL' },
      { name: 'dup', keyword: 'ホテル' },
      { name: 'x', keyword: '   ' },
      { name: 'y' },
      'str',
      null,
    ]);
    expect(r).toEqual([
      { name: '第1話', keyword: '第1話' },
      { name: 'ホテル', keyword: 'ホテル' },
      { name: 'HOTEL', keyword: 'HOTEL' },
    ]);
    expect(normalizeSavedSearches({})).toEqual([]);
  });
  it('追加: 前後の空白を除いて末尾へ。空・保存済み(大文字小文字違いも)は足さない', () => {
    const a = addSavedSearch([], '  Hotel ');
    expect(a).toEqual([{ name: 'Hotel', keyword: 'Hotel' }]);
    expect(addSavedSearch(a, 'hotel')).toEqual(a);
    expect(addSavedSearch(a, '   ')).toEqual(a);
    expect(addSavedSearch(a, '第1話')).toHaveLength(2);
  });
  it('検索: 前後の空白と大文字小文字を無視して引ける', () => {
    const a = addSavedSearch([], 'Hotel');
    expect(findSavedSearch(a, ' HOTEL ')?.keyword).toBe('Hotel');
    expect(findSavedSearch(a, '')).toBeUndefined();
    expect(findSavedSearch(a, 'x')).toBeUndefined();
  });
  it('削除・名前変更。名前を空にするとキーワードに戻る', () => {
    const a = addSavedSearch(addSavedSearch([], 'Hotel'), '第1話');
    expect(removeSavedSearch(a, 'hotel')).toEqual([{ name: '第1話', keyword: '第1話' }]);
    const b = renameSavedSearch(a, 'Hotel', ' 宿 ');
    expect(b[0]).toEqual({ name: '宿', keyword: 'Hotel' });
    expect(renameSavedSearch(b, 'Hotel', '  ')[0].name).toBe('Hotel');
    expect(a[0].name).toBe('Hotel'); // 元は変わらない
  });
});

describe('グループの開閉', () => {
  it('切り替えるたびに、閉じる・開くが入れ替わる。元の配列は変えない', () => {
    const closed = toggleSection([], 'favorites');
    expect(closed).toEqual(['favorites']);
    expect(toggleSection(closed, 'searches')).toEqual(['favorites', 'searches']);
    expect(toggleSection(closed, 'favorites')).toEqual([]);
    expect(closed).toEqual(['favorites']);
  });
  it('正規化: 未知の値・重複・配列以外を除く', () => {
    expect(normalizeCollapsed(['searches', 'nope', 5, 'searches', 'favorites'])).toEqual(['favorites', 'searches']);
    expect(normalizeCollapsed('favorites')).toEqual([]);
    expect(normalizeCollapsed(undefined)).toEqual([]);
  });
});

describe('表示設定への保存', () => {
  it('既定値: サイドバーは開いていて、グループはすべて開き、お気に入り・保存した検索は空', () => {
    const d = defaultViewSettings();
    expect(d.sidebarOpen).toBe(true);
    expect(d.sidebarWidth).toBe(SIDEBAR_DEFAULT_WIDTH);
    expect(d.sidebarCollapsed).toEqual([]);
    expect(d.favoriteFolders).toEqual([]);
    expect(d.savedSearches).toEqual([]);
  });
  it('保存→復元で同じ内容に戻る', () => {
    const v = {
      ...defaultViewSettings(),
      sidebarOpen: false,
      sidebarWidth: 300,
      sidebarCollapsed: ['searches' as const],
      favoriteFolders: ['X:\\動画\\A'],
      savedSearches: [{ name: '宿', keyword: 'ホテル' }],
    };
    expect(parseViewSettings(serializeViewSettings(v))).toEqual(v);
  });
  it('サイドバーの項目が無い古い設定でも、既定値で起動できる', () => {
    const r = parseViewSettings(JSON.stringify({ display: 'files', lastSearch: 'x' }));
    expect(r.display).toBe('files');
    expect(r.sidebarOpen).toBe(true);
    expect(r.sidebarWidth).toBe(SIDEBAR_DEFAULT_WIDTH);
    expect(r.sidebarCollapsed).toEqual([]);
    expect(r.favoriteFolders).toEqual([]);
    expect(r.savedSearches).toEqual([]);
  });
  it('不正な値は既定値や空に直る', () => {
    const r = parseViewSettings(
      JSON.stringify({ sidebarOpen: 'yes', sidebarWidth: 5, favoriteFolders: 'x', savedSearches: [{ keyword: 7 }] }),
    );
    expect(r.sidebarOpen).toBe(true);
    expect(r.sidebarWidth).toBe(SIDEBAR_MIN_WIDTH);
    expect(r.favoriteFolders).toEqual([]);
    expect(r.savedSearches).toEqual([]);
  });
  it('clone は配列を共有しない', () => {
    const v = {
      ...defaultViewSettings(),
      sidebarCollapsed: ['favorites' as const],
      favoriteFolders: ['X:\\a'],
      pinnedFolders: ['X:\\p'],
      savedSearches: [{ name: 'a', keyword: 'a' }],
    };
    const c = cloneViewSettings(v);
    c.sidebarCollapsed.push('searches');
    expect(v.sidebarCollapsed).toEqual(['favorites']);
    c.favoriteFolders.push('X:\\b');
    c.pinnedFolders.push('X:\\q');
    c.savedSearches[0].name = 'changed';
    expect(v.favoriteFolders).toEqual(['X:\\a']);
    expect(v.pinnedFolders).toEqual(['X:\\p']);
    expect(v.savedSearches[0].name).toBe('a');
  });
});

describe('moveFavorite(ブックマークのドラッグ並べ替え)', () => {
  // gap は「項目と項目の間」の番号。0 が先頭の手前、list.length が末尾の後ろ。
  const list = ['A', 'B', 'C', 'D'];

  it('前の項目を、後ろへ移す(a を c の後ろ=gap 3 へ)', () => {
    expect(moveFavorite(list, 'A', 3)).toEqual(['B', 'C', 'A', 'D']);
  });
  it('末尾へ移す(gap = 件数)', () => {
    expect(moveFavorite(list, 'A', 4)).toEqual(['B', 'C', 'D', 'A']);
  });
  it('後ろの項目を、前へ移す', () => {
    expect(moveFavorite(list, 'D', 0)).toEqual(['D', 'A', 'B', 'C']);
    expect(moveFavorite(list, 'D', 2)).toEqual(['A', 'B', 'D', 'C']);
  });
  it('自分の手前・直後(位置が変わらない場所)へは、動かない', () => {
    expect(moveFavorite(list, 'B', 1)).toEqual(list);
    expect(moveFavorite(list, 'B', 2)).toEqual(list);
    expect(moveFavorite(list, 'A', 0)).toEqual(list);
    expect(moveFavorite(list, 'D', 4)).toEqual(list);
  });
  it('gap は 0〜件数に丸める。数値でなければ動かさない', () => {
    expect(moveFavorite(list, 'C', -5)).toEqual(['C', 'A', 'B', 'D']);
    expect(moveFavorite(list, 'C', 99)).toEqual(['A', 'B', 'D', 'C']);
    expect(moveFavorite(list, 'C', NaN)).toEqual(list);
    expect(moveFavorite(list, 'C', 1.9)).toEqual(['A', 'C', 'B', 'D']);
  });
  it('一覧に無い項目は、そのまま。大文字小文字・区切りの違いは同じフォルダとして探す', () => {
    expect(moveFavorite(list, 'Z', 0)).toEqual(list);
    expect(moveFavorite(['X:\\動画\\a', 'X:\\動画\\b'], 'x:/動画/B/', 0)).toEqual(['X:\\動画\\b', 'X:\\動画\\a']);
  });
  it('元の配列は変えない。並べ替えても、項目は増減しない', () => {
    const src = ['A', 'B', 'C'];
    const moved = moveFavorite(src, 'A', 3);
    expect(src).toEqual(['A', 'B', 'C']);
    expect([...moved].sort()).toEqual(['A', 'B', 'C']);
  });
  it('空の一覧でも壊れない', () => {
    expect(moveFavorite([], 'A', 0)).toEqual([]);
  });
});

describe('moveSavedSearch(フィルターのドラッグ並べ替え)', () => {
  const s = (name: string, keyword = name): SavedSearch => ({ name, keyword });
  const list = [s('宿', 'ホテル'), s('アニメ'), s('古い'), s('新しい')];
  const names = (l: SavedSearch[]) => l.map((x) => x.name);

  it('項目を、gap の手前へ移す(名前とキーワードはそのまま)', () => {
    expect(names(moveSavedSearch(list, 'ホテル', 3))).toEqual(['アニメ', '古い', '宿', '新しい']);
    expect(names(moveSavedSearch(list, '新しい', 0))).toEqual(['新しい', '宿', 'アニメ', '古い']);
    expect(moveSavedSearch(list, 'ホテル', 4).at(-1)).toEqual({ name: '宿', keyword: 'ホテル' });
  });
  it('位置が変わらない場所・一覧に無いキーワードは、そのまま', () => {
    expect(moveSavedSearch(list, 'アニメ', 1)).toEqual(list);
    expect(moveSavedSearch(list, 'アニメ', 2)).toEqual(list);
    expect(moveSavedSearch(list, '無い', 0)).toEqual(list);
    expect(moveSavedSearch(list, 'アニメ', NaN)).toEqual(list);
  });
  it('キーワードは、前後の空白・大文字小文字を無視して探す', () => {
    const l = [s('A', 'Hotel'), s('B', 'anime')];
    expect(names(moveSavedSearch(l, '  ANIME ', 0))).toEqual(['B', 'A']);
  });
  it('元の配列と項目は変えない(返す項目はコピー)', () => {
    const src = [s('a'), s('b'), s('c')];
    const moved = moveSavedSearch(src, 'a', 3);
    expect(names(src)).toEqual(['a', 'b', 'c']);
    moved[0].name = '変更';
    expect(src[1].name).toBe('b');
    expect(names(moveSavedSearch([], 'a', 0))).toEqual([]);
  });
});

describe('ピン留めしたフォルダの保存', () => {
  it('既定値は空で、お気に入りとは別に保存・復元される', () => {
    expect(defaultViewSettings().pinnedFolders).toEqual([]);
    const v = { ...defaultViewSettings(), favoriteFolders: ['X:\\a'], pinnedFolders: ['X:\\b', 'X:\\c'] };
    const r = parseViewSettings(serializeViewSettings(v));
    expect(r.pinnedFolders).toEqual(['X:\\b', 'X:\\c']);
    expect(r.favoriteFolders).toEqual(['X:\\a']);
  });
  it('ピン留めの項目が無い古い設定でも、空で起動できる', () => {
    expect(parseViewSettings(JSON.stringify({ favoriteFolders: ['X:\\a'] })).pinnedFolders).toEqual([]);
  });
  it('不正な値・重複は取り除く(大文字小文字・区切りの違いは同じフォルダ)', () => {
    expect(parseViewSettings(JSON.stringify({ pinnedFolders: 'x' })).pinnedFolders).toEqual([]);
    const r = parseViewSettings(JSON.stringify({ pinnedFolders: ['X:\\a', 'x:/A/', 7, '', 'X:\\b'] }));
    expect(r.pinnedFolders).toEqual(['X:\\a', 'X:\\b']);
  });
  it('togglePinned: 付け外しができ、仮想の最上位(空)は付けられない', () => {
    expect(togglePinned([], 'X:\\a')).toEqual(['X:\\a']);
    expect(togglePinned(['X:\\a'], 'x:/A/')).toEqual([]);
    expect(togglePinned([], '')).toEqual([]);
    expect(isPinned(['X:\\a'], 'x:\\A')).toBe(true);
  });
});
