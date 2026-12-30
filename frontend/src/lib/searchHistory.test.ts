import { describe, expect, it } from 'vitest';
import {
  addSearchHistory,
  clampHistoryMax,
  normalizeSearchHistory,
  removeSearchHistory,
  SEARCH_HISTORY_DEFAULT_MAX,
  SEARCH_HISTORY_LIMIT,
} from './searchHistory';
import { cloneViewSettings, defaultViewSettings, parseViewSettings, serializeViewSettings } from './viewSettings';

describe('検索履歴の件数の設定', () => {
  it('既定は 10 件', () => {
    expect(SEARCH_HISTORY_DEFAULT_MAX).toBe(10);
    expect(defaultViewSettings().searchHistoryMax).toBe(10);
  });
  it('0〜上限の整数に丸める(0 は残さない)', () => {
    expect(clampHistoryMax(0)).toBe(0);
    expect(clampHistoryMax(25)).toBe(25);
    expect(clampHistoryMax(7.6)).toBe(8);
    expect(clampHistoryMax(-3)).toBe(0);
    expect(clampHistoryMax(9999)).toBe(SEARCH_HISTORY_LIMIT);
  });
  it('数値でなければ既定値', () => {
    expect(clampHistoryMax(null)).toBe(10);
    expect(clampHistoryMax('5')).toBe(10);
    expect(clampHistoryMax(NaN)).toBe(10);
    expect(clampHistoryMax(undefined)).toBe(10);
  });
});

describe('addSearchHistory', () => {
  it('新しい検索語が先頭に入る', () => {
    expect(addSearchHistory(['b'], 'a', 10)).toEqual(['a', 'b']);
  });
  it('前後の空白は取り除く', () => {
    expect(addSearchHistory([], '  ホテル 第1  ', 10)).toEqual(['ホテル 第1']);
  });
  it('空・空白だけの語は足さない', () => {
    expect(addSearchHistory(['a'], '', 10)).toEqual(['a']);
    expect(addSearchHistory(['a'], '   ', 10)).toEqual(['a']);
  });
  it('同じ語(大文字小文字・前後の空白の違いは同じ)は、先頭へ移して1件にする', () => {
    expect(addSearchHistory(['c', 'Hotel', 'a'], ' hotel ', 10)).toEqual(['hotel', 'c', 'a']);
  });
  it('上限を超えたら、古いもの(末尾)から捨てる', () => {
    expect(addSearchHistory(['c', 'b', 'a'], 'd', 3)).toEqual(['d', 'c', 'b']);
  });
  it('件数が 0 なら、何も残さない', () => {
    expect(addSearchHistory(['a'], 'b', 0)).toEqual([]);
  });
  it('元の配列は書き換えない', () => {
    const src = ['a', 'b'];
    addSearchHistory(src, 'c', 10);
    expect(src).toEqual(['a', 'b']);
  });
});

describe('removeSearchHistory', () => {
  it('指定の語を外す(大文字小文字は区別しない)。他は残る', () => {
    expect(removeSearchHistory(['a', 'Hotel', 'b'], 'hotel')).toEqual(['a', 'b']);
  });
  it('無い語を外しても変わらない', () => {
    expect(removeSearchHistory(['a'], 'x')).toEqual(['a']);
  });
});

describe('normalizeSearchHistory', () => {
  it('配列でなければ空', () => {
    expect(normalizeSearchHistory('x')).toEqual([]);
    expect(normalizeSearchHistory(null)).toEqual([]);
  });
  it('文字列以外・空・重複を除き、前後の空白を取る', () => {
    expect(normalizeSearchHistory(['a', 7, '', '  ', ' A ', 'b', null])).toEqual(['a', 'b']);
  });
  it('件数を超える分は、末尾から捨てる', () => {
    expect(normalizeSearchHistory(['a', 'b', 'c'], 2)).toEqual(['a', 'b']);
    expect(normalizeSearchHistory(['a', 'b'], 0)).toEqual([]);
  });
});

describe('表示設定への保存', () => {
  it('履歴は既定で空', () => {
    expect(defaultViewSettings().searchHistory).toEqual([]);
  });
  it('保存→復元で同じ内容に戻る', () => {
    const v = { ...defaultViewSettings(), searchHistory: ['ホテル', 'アニメ'], searchHistoryMax: 20 };
    const r = parseViewSettings(serializeViewSettings(v));
    expect(r.searchHistory).toEqual(['ホテル', 'アニメ']);
    expect(r.searchHistoryMax).toBe(20);
  });
  it('履歴の項目が無い古い設定でも、空・既定の件数で起動できる', () => {
    const r = parseViewSettings(JSON.stringify({ display: 'files' }));
    expect(r.searchHistory).toEqual([]);
    expect(r.searchHistoryMax).toBe(10);
  });
  it('不正な値は直る(件数の範囲外・履歴の型違い)', () => {
    const r = parseViewSettings(JSON.stringify({ searchHistory: 'x', searchHistoryMax: 1000 }));
    expect(r.searchHistory).toEqual([]);
    expect(r.searchHistoryMax).toBe(SEARCH_HISTORY_LIMIT);
  });
  it('復元時に、件数を超えた履歴は切り詰める', () => {
    const r = parseViewSettings(JSON.stringify({ searchHistory: ['a', 'b', 'c'], searchHistoryMax: 2 }));
    expect(r.searchHistory).toEqual(['a', 'b']);
  });
  it('件数 0 で保存すると、履歴は空になって復元される', () => {
    const r = parseViewSettings(JSON.stringify({ searchHistory: ['a'], searchHistoryMax: 0 }));
    expect(r.searchHistory).toEqual([]);
    expect(r.searchHistoryMax).toBe(0);
  });
  it('clone は履歴の配列を共有しない', () => {
    const v = { ...defaultViewSettings(), searchHistory: ['a'] };
    const c = cloneViewSettings(v);
    c.searchHistory.push('b');
    expect(v.searchHistory).toEqual(['a']);
  });
});
