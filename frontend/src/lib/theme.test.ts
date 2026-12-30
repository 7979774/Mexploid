import { describe, expect, it } from 'vitest';
import {
  BASE_PRESETS,
  contrast,
  addSavedColor,
  DEFAULT_BASE_COLOR,
  MAX_SAVED_COLORS,
  normalizeSavedColors,
  DEFAULT_THEME,
  DEFAULT_THEME_COLOR,
  mix,
  normalizeThemeColor,
  onColor,
  parseHex,
  readableAccent,
  THEME_PRESETS,
  themeVars,
} from './theme';
import { defaultViewSettings, parseViewSettings, serializeViewSettings } from './viewSettings';

describe('theme', () => {
  it('parseHex: #rgb / #rrggbb / 大文字 / # なし、不正は null', () => {
    expect(parseHex('#e84592')).toEqual([232, 69, 146]);
    expect(parseHex('E84592')).toEqual([232, 69, 146]);
    expect(parseHex('#fa0')).toEqual([255, 170, 0]);
    expect(parseHex('  #FFF ')).toEqual([255, 255, 255]);
    for (const bad of ['', '#12', '#12345', '#gggggg', 'red', '#1234567']) expect(parseHex(bad)).toBeNull();
  });

  it('normalizeThemeColor: 小文字の #rrggbb に揃え、不正・型違いは既定色', () => {
    expect(normalizeThemeColor('#FA0')).toBe('#ffaa00');
    expect(normalizeThemeColor('3B82F6')).toBe('#3b82f6');
    expect(normalizeThemeColor('nope')).toBe(DEFAULT_THEME_COLOR);
    expect(normalizeThemeColor(123)).toBe(DEFAULT_THEME_COLOR);
    expect(normalizeThemeColor(null)).toBe(DEFAULT_THEME_COLOR);
  });

  it('contrast: 白と黒は 21、同じ色は 1', () => {
    expect(contrast([255, 255, 255], [0, 0, 0])).toBeCloseTo(21, 5);
    expect(contrast([10, 20, 30], [10, 20, 30])).toBeCloseTo(1, 5);
  });

  it('onColor: 暗い色には白、明るい色には黒を選ぶ', () => {
    expect(onColor('#000000')).toBe('#ffffff');
    expect(onColor('#1e3a8a')).toBe('#ffffff');
    expect(onColor('#ffffff')).toBe('#111111');
    expect(onColor('#f0c020')).toBe('#111111'); // イエローの上に白は読めない
    expect(onColor('#e84592')).toBe('#ffffff'); // 既定のピンクは、白が読める
  });

  it('プリセットは、どれも文字が読める(コントラスト 3 以上)', () => {
    for (const p of THEME_PRESETS) {
      const bg = parseHex(p.color)!;
      const fg = parseHex(onColor(p.color))!;
      expect(contrast(bg, fg), p.name).toBeGreaterThanOrEqual(3);
    }
  });

  it('mix: 端の値と中間', () => {
    expect(mix('#000000', '#ffffff', 0)).toBe('#000000');
    expect(mix('#000000', '#ffffff', 1)).toBe('#ffffff');
    expect(mix('#000000', '#ffffff', 0.5)).toBe('#808080');
    expect(mix('#ff0000', '#000000', 0.22)).toBe('#c70000');
  });

  it('themeVars: メイン・アクセントは別々に決まり、文字色とオーバーレイは明暗に合わせる', () => {
    const v = themeVars({ ...DEFAULT_THEME, main: '#f0c020', accent: '#3b82f6' });
    expect(v['--bar']).toBe('#f0c020');
    expect(v['--on-bar']).toBe('#111111'); // 明るいバーには黒
    expect(v['--bar-overlay']).toContain('255, 255, 255');
    expect(v['--accent']).toBe('#3b82f6');
    expect(v['--on-accent']).toBe('#ffffff'); // アクセントの文字色は、メインとは独立に決まる
    // 不正な色でも、既定のテーマになる。アクセントが不正ならメインに合わせる。
    expect(themeVars({ base: 'x', main: 'zzz', accent: 'q' })['--bar']).toBe(DEFAULT_THEME_COLOR);
    expect(themeVars({ ...DEFAULT_THEME, main: '#3b82f6', accent: 'q' })['--accent']).toBe('#3b82f6');
    expect(themeVars({ ...DEFAULT_THEME, base: 'x' })['--bg']).toBe(DEFAULT_BASE_COLOR);
  });

  it('themeVars: 既定のベースは、これまでの配色と同じ(背景・面・文字)', () => {
    const v = themeVars(DEFAULT_THEME);
    expect(v['--bg']).toBe('#161f2b');
    expect(v['--text']).toBe('#e8ecf1');
    // 面は背景より明るく、段階的に離れる
    const lum = (h: string) => parseHex(h)!.reduce((a, b) => a + b, 0);
    expect(lum(v['--surface'])).toBeGreaterThan(lum(v['--bg']));
    expect(lum(v['--surface-2'])).toBeGreaterThan(lum(v['--surface']));
    expect(lum(v['--surface-3'])).toBeGreaterThan(lum(v['--surface-2']));
  });

  it('themeVars: 明るいベースでは、暗い文字と、背景より暗い面になる', () => {
    const v = themeVars({ ...DEFAULT_THEME, base: '#f1f4f8' });
    expect(v['--text']).toBe('#1b2430');
    const lum = (h: string) => parseHex(h)!.reduce((a, b) => a + b, 0);
    expect(lum(v['--surface-2'])).toBeLessThan(lum(v['--bg']));
  });

  it('ベースのプリセットは、どれも本文が読める(コントラスト 4.5 以上)', () => {
    for (const p of BASE_PRESETS) {
      const v = themeVars({ ...DEFAULT_THEME, base: p.color });
      expect(contrast(parseHex(v['--bg'])!, parseHex(v['--text'])!), p.name).toBeGreaterThanOrEqual(4.5);
      expect(contrast(parseHex(v['--surface-2'])!, parseHex(v['--text-dim'])!), p.name + ' dim').toBeGreaterThanOrEqual(3);
    }
  });
});

describe('viewSettings.themeColor', () => {
  it('既定は既定色で、保存して読み戻せる', () => {
    expect(defaultViewSettings().themeColor).toBe(DEFAULT_THEME_COLOR);
    const v = { ...defaultViewSettings(), themeColor: '#3b82f6' };
    expect(parseViewSettings(serializeViewSettings(v)).themeColor).toBe('#3b82f6');
  });

  it('古い設定(項目なし)・不正な値は、既定色にする。#rgb は正規化する', () => {
    expect(parseViewSettings(JSON.stringify({ display: 'files' })).themeColor).toBe(DEFAULT_THEME_COLOR);
    expect(parseViewSettings(JSON.stringify({ themeColor: 'red' })).themeColor).toBe(DEFAULT_THEME_COLOR);
    expect(parseViewSettings(JSON.stringify({ themeColor: 42 })).themeColor).toBe(DEFAULT_THEME_COLOR);
    expect(parseViewSettings(JSON.stringify({ themeColor: '#FA0' })).themeColor).toBe('#ffaa00');
  });
});

describe('viewSettings: ベース・アクセント', () => {
  it('既定値で保存して読み戻せる', () => {
    const d = defaultViewSettings();
    expect(d.baseColor).toBe(DEFAULT_BASE_COLOR);
    expect(d.accentColor).toBe(DEFAULT_THEME_COLOR);
    const v = { ...d, baseColor: '#101114', accentColor: '#2fb67a' };
    const r = parseViewSettings(serializeViewSettings(v));
    expect(r.baseColor).toBe('#101114');
    expect(r.accentColor).toBe('#2fb67a');
  });

  it('古い設定(アクセントなし)は、メインカラーと同じ色にして、見た目を変えない', () => {
    const r = parseViewSettings(JSON.stringify({ themeColor: '#3b82f6' }));
    expect(r.accentColor).toBe('#3b82f6');
    expect(r.baseColor).toBe(DEFAULT_BASE_COLOR);
  });

  it('不正な値は既定に戻す', () => {
    const r = parseViewSettings(JSON.stringify({ baseColor: 'red', accentColor: 5 }));
    expect(r.baseColor).toBe(DEFAULT_BASE_COLOR);
    expect(r.accentColor).toBe(DEFAULT_THEME_COLOR);
  });
});

describe('保存したカスタム色', () => {
  it('normalizeSavedColors: 不正・重複を除き、小文字に揃え、上限まで', () => {
    expect(normalizeSavedColors(['#FA0', 'x', 5, '#ffaa00', '#3B82F6'])).toEqual(['#ffaa00', '#3b82f6']);
    expect(normalizeSavedColors('nope')).toEqual([]);
    const many = Array.from({ length: 40 }, (_, i) => '#' + (i + 1).toString(16).padStart(6, '0'));
    expect(normalizeSavedColors(many)).toHaveLength(MAX_SAVED_COLORS);
  });

  it('addSavedColor: 先頭に足す・既にあれば先頭へ移す・あふれたら古い方を捨てる', () => {
    expect(addSavedColor(['#111111', '#222222'], '#333333')).toEqual(['#333333', '#111111', '#222222']);
    expect(addSavedColor(['#111111', '#222222'], '#222222')).toEqual(['#222222', '#111111']);
    expect(addSavedColor(['#111111'], 'zzz')).toEqual(['#111111']);
    const full = Array.from({ length: MAX_SAVED_COLORS }, (_, i) => '#' + (i + 1).toString(16).padStart(6, '0'));
    const next = addSavedColor(full, '#abcdef');
    expect(next).toHaveLength(MAX_SAVED_COLORS);
    expect(next[0]).toBe('#abcdef');
    expect(next).not.toContain(full[full.length - 1]);
  });

  it('表示設定に保存して読み戻せる。古い設定は空', () => {
    const v = { ...defaultViewSettings(), savedColors: ['#123456', '#abcdef'] };
    expect(parseViewSettings(serializeViewSettings(v)).savedColors).toEqual(['#123456', '#abcdef']);
    expect(parseViewSettings(JSON.stringify({ display: 'files' })).savedColors).toEqual([]);
  });
});

describe('readableAccent', () => {
  it('読める色はそのまま、読めない色(明るい面に黄色など)は文字色の方へ寄せて、4.5 以上にする', () => {
    expect(readableAccent('#5cc8ff', '#243244', '#e8ecf1')).toBe('#5cc8ff');
    const c = readableAccent('#f0c020', '#dfe3e8', '#1b2430');
    expect(c).not.toBe('#f0c020');
    expect(contrast(parseHex(c)!, parseHex('#dfe3e8')!)).toBeGreaterThanOrEqual(4.5);
  });

  it('全プリセットのアクセントが、全ベースの上で読める(themeVars の --accent-fg)', () => {
    for (const b of BASE_PRESETS) {
      for (const a of THEME_PRESETS) {
        const v = themeVars({ base: b.color, main: a.color, accent: a.color });
        expect(contrast(parseHex(v['--accent-fg'])!, parseHex(v['--surface-2'])!), `${b.name}/${a.name}`).toBeGreaterThanOrEqual(4.5);
      }
    }
  });
});

describe('新着の色', () => {
  it('リボンの色はアクセントカラーに追従し、暗い帯の上でも読める', () => {
    for (const a of THEME_PRESETS) {
      const v = themeVars({ ...DEFAULT_THEME, accent: a.color });
      expect(v['--st-new'], a.name).toBeUndefined(); // 「未視聴」バッジの色は、テーマでは変えない
      expect(contrast(parseHex(v['--ribbon-fg'])!, parseHex('#0c0e14')!), a.name).toBeGreaterThanOrEqual(4.5);
    }
  });
});

describe('viewSettings: 前回のフォルダ・絞り込み・検索語(起動時の復元用)', () => {
  it('既定はどこも開いておらず、保存して読み戻せる', () => {
    const d = defaultViewSettings();
    expect(d.lastFolderId).toBeNull();
    expect(d.lastFilter).toBe('all');
    expect(d.lastSearch).toBe('');
    const v = { ...d, lastFolderId: 'x:\\動画\\2025', lastFilter: 'unwatched' as const, lastSearch: '第1話' };
    const r = parseViewSettings(serializeViewSettings(v));
    expect(r.lastFolderId).toBe('x:\\動画\\2025');
    expect(r.lastFilter).toBe('unwatched');
    expect(r.lastSearch).toBe('第1話');
  });

  it('古い設定(項目なし)・不正な値は、既定(最上位・すべて・空)にする', () => {
    const r = parseViewSettings(JSON.stringify({ display: 'files' }));
    expect(r.lastFolderId).toBeNull();
    expect(r.lastFilter).toBe('all');
    expect(r.lastSearch).toBe('');
    const bad = parseViewSettings(JSON.stringify({ lastFolderId: 5, lastFilter: 'nope', lastSearch: 42 }));
    expect(bad.lastFolderId).toBeNull();
    expect(bad.lastFilter).toBe('all');
    expect(bad.lastSearch).toBe('');
  });
});
