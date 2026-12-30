import { afterEach, describe, expect, it } from 'vitest';
import { language, resolveLanguage, setLanguage, t } from './i18n.svelte';
import { messages } from './messages';
import { scanMessage } from './scanMessage';
import { watchInfo } from './format';

afterEach(() => setLanguage('ja'));

describe('言語の決め方', () => {
  it('ja / en はそのまま。auto と不正な値は、環境が日本語なら日本語、それ以外は英語', () => {
    expect(resolveLanguage('ja', 'en-US')).toBe('ja');
    expect(resolveLanguage('en', 'ja-JP')).toBe('en');
    expect(resolveLanguage('auto', 'ja-JP')).toBe('ja');
    expect(resolveLanguage('auto', 'JA')).toBe('ja');
    expect(resolveLanguage('auto', 'en-GB')).toBe('en');
    expect(resolveLanguage('auto', 'fr-FR')).toBe('en');
    expect(resolveLanguage('xx', 'ja')).toBe('ja');
    expect(resolveLanguage('', '')).toBe('en');
  });
});

describe('文言', () => {
  it('すべてのキーに、日本語と英語の両方がある', () => {
    for (const [key, m] of Object.entries(messages)) {
      expect(m.ja.trim(), key).not.toBe('');
      expect(m.en.trim(), key).not.toBe('');
    }
  });

  it('差し込む値の名前が、日本語と英語でそろっている', () => {
    const names = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((x) => x[1]).sort();
    for (const [key, m] of Object.entries(messages)) {
      expect(names(m.en), key).toEqual(names(m.ja));
    }
  });

  it('言語を切り替えると、t() の結果が変わる', () => {
    setLanguage('en');
    expect(language()).toBe('en');
    expect(t('watch.watched')).toBe('Watched');
    expect(watchInfo({ watched: false, lastPositionMs: 30_000, durationMs: 60_000 }).label).toBe('In progress 50%');
    setLanguage('ja');
    expect(t('watch.watched')).toBe('視聴済み');
  });

  it('英語では、件数が 1 のときに単数形を使う', () => {
    setLanguage('en');
    expect(t('folder.videos', { n: 1 })).toBe('1 video');
    expect(t('folder.videos', { n: 2 })).toBe('2 videos');
    setLanguage('ja');
    expect(t('folder.videos', { n: 1 })).toBe('1 個の動画');
  });

  it('知らない名前の差し込みは、そのまま残す', () => {
    expect(t('watch.resumeFrom', {})).toBe('続きから {time}');
  });

  it('スキャン完了の通知も切り替わる', () => {
    setLanguage('en');
    const d = { added: 1, removed: 0, total: 5, error: '', missingRoots: null, auto: false, periodic: true };
    expect(scanMessage(d)?.text).toBe('Scheduled scan finished: 5 videos (1 added / 0 removed)');
  });
});
