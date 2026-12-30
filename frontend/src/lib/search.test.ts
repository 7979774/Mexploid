import { describe, expect, it } from 'vitest';
import { matchesSearch, parseSearch } from './search';
import type { Video } from './types';

function vid(path: string): Video {
  return {
    path,
    watched: false,
    lastPlayedAt: '',
    lastPositionMs: 0,
    addedAt: '2026-01-01T00:00:00Z',
    sizeBytes: 0,
    modifiedAt: '2026-01-01T00:00:00Z',
    durationMs: 0,
    width: 0,
    height: 0,
    fps: 0,
    probed: false,
  };
}

const hit = (path: string, search: string): boolean => matchesSearch(vid(path), parseSearch(search));

describe('parseSearch', () => {
  it('空・空白だけは語なし', () => {
    expect(parseSearch('')).toEqual({ include: [], exclude: [] });
    expect(parseSearch('  \u3000 ')).toEqual({ include: [], exclude: [] });
  });
  it('スペース(全角も)区切りは AND の語。小文字にそろえる', () => {
    expect(parseSearch('ホテル 第1\u3000HOTEL')).toEqual({ include: ['ホテル', '第1', 'hotel'], exclude: [] });
  });
  it('語の先頭の - は NOT。途中の - はふつうの文字', () => {
    expect(parseSearch('ホテル -第10 23Q1-10')).toEqual({ include: ['ホテル', '23q1-10'], exclude: ['第10'] });
  });
  it('引用符で、空白を含む1つの語にできる。引用符で始めれば、先頭の - も文字', () => {
    expect(parseSearch('"第1 話" -"a b"')).toEqual({ include: ['第1 話'], exclude: ['a b'] });
    expect(parseSearch('"-10"')).toEqual({ include: ['-10'], exclude: [] });
  });
  it('入力途中の形でも例外にしない: - だけ・閉じていない引用符', () => {
    expect(parseSearch('-')).toEqual({ include: [], exclude: [] });
    expect(parseSearch('ホテル -')).toEqual({ include: ['ホテル'], exclude: [] });
    expect(parseSearch('ホテル "第1 ')).toEqual({ include: ['ホテル', '第1 '], exclude: [] });
    expect(parseSearch('""')).toEqual({ include: [], exclude: [] });
  });
});

describe('matchesSearch', () => {
  const a = 'X:\\動画\\25Q2\\ホテル\\第1話.mkv';
  const b = 'X:\\動画\\25Q2\\ホテル\\第10話.mkv';
  const c = 'X:\\動画\\25Q3\\別作品\\第1話.mkv';

  it('語なしは、すべてヒット', () => {
    expect(hit(a, '')).toBe(true);
    expect(hit(a, '-')).toBe(true);
  });
  it('1語は、従来どおり(ファイル名か直下の親フォルダ名・大文字小文字を区別しない)', () => {
    expect(hit(a, '第1')).toBe(true);
    expect(hit(a, 'ホテル')).toBe(true);
    expect(hit(a, '25Q2')).toBe(false); // 祖先フォルダ名は見ない
    expect(hit('X:\\v\\Hotel\\a.mp4', 'HOTEL')).toBe(true);
  });
  it('AND: すべての語に一致するときだけ。語ごとに、ファイル名と親フォルダ名のどちらでもよい', () => {
    expect(hit(a, 'ホテル 第1')).toBe(true);
    expect(hit(b, 'ホテル 第1')).toBe(true);
    expect(hit(c, 'ホテル 第1')).toBe(false);
    expect(hit(a, 'ホテル 第2')).toBe(false);
  });
  it('NOT: 一致する動画を除く(ファイル名でも親フォルダ名でも)', () => {
    expect(hit(a, 'ホテル -第10')).toBe(true);
    expect(hit(b, 'ホテル -第10')).toBe(false);
    expect(hit(c, '-ホテル')).toBe(true);
    expect(hit(a, '-ホテル')).toBe(false);
  });
  it('NOT だけの検索は、一致しないものすべて', () => {
    expect(hit(a, '-第10')).toBe(true);
    expect(hit(b, '-第10')).toBe(false);
  });
  it('AND と NOT の組み合わせ', () => {
    expect(hit(a, '第1 -別作品')).toBe(true);
    expect(hit(c, '第1 -別作品')).toBe(false);
  });
});
