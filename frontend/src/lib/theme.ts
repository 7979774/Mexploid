// テーマカラー。次の3色を決め、そこから、文字色・ホバー色・面の色などを計算する。
//   ベース   … 画面の背景と、その上の面(パネル・枠線)。明るい色を選べば、ライトな配色になる。
//   メイン   … タイトルバー(上部のバー)。
//   アクセント … ボタン・選択中のフィルタなどの強調色。
// 視聴状況の色(未視聴=ピンク、途中=琥珀色、視聴済み=緑)は、意味を持つ色なので、テーマでは変えない。

import type { MessageKey } from './messages';

/** メインカラーの既定色(設定の項目名は、以前からの themeColor のまま)。 */
export const DEFAULT_THEME_COLOR = '#e84592';
export const DEFAULT_BASE_COLOR = '#161f2b';
export const DEFAULT_ACCENT_COLOR = DEFAULT_THEME_COLOR;

/** 3色の組。 */
export interface Theme {
  base: string;
  main: string;
  accent: string;
}

/** 保存できるカスタム色の上限。 */
export const MAX_SAVED_COLORS = 16;

/** カスタム色の一覧を整える(不正な値を除き、小文字の #rrggbb に揃え、重複を除いて、上限までにする)。 */
export function normalizeSavedColors(input: unknown): string[] {
  if (!Array.isArray(input)) return [];
  const out: string[] = [];
  for (const c of input) {
    const rgb = typeof c === 'string' ? parseHex(c) : null;
    if (!rgb) continue;
    const hex = toHex(rgb);
    if (!out.includes(hex)) out.push(hex);
  }
  return out.slice(0, MAX_SAVED_COLORS);
}

/** 色を、一覧の先頭に足す(既にあれば先頭へ移す。あふれた古い色は捨てる)。 */
export function addSavedColor(list: readonly string[], color: string): string[] {
  const rgb = parseHex(color);
  if (!rgb) return [...list];
  const hex = toHex(rgb);
  return [hex, ...list.filter((c) => c !== hex)].slice(0, MAX_SAVED_COLORS);
}

export const DEFAULT_THEME: Theme = { base: DEFAULT_BASE_COLOR, main: DEFAULT_THEME_COLOR, accent: DEFAULT_ACCENT_COLOR };

export interface ThemePreset {
  /** 色の名前の文言のキー(t() で表示する)。 */
  name: MessageKey;
  color: string;
}

export const THEME_PRESETS: readonly ThemePreset[] = [
  { name: 'color.pink', color: DEFAULT_THEME_COLOR },
  { name: 'color.red', color: '#e5484d' },
  { name: 'color.orange', color: '#ee7b1f' },
  { name: 'color.yellow', color: '#f0c020' },
  { name: 'color.green', color: '#2fb67a' },
  { name: 'color.teal', color: '#159fb0' },
  { name: 'color.blue', color: '#3b82f6' },
  { name: 'color.purple', color: '#8b5cf6' },
  { name: 'color.gray', color: '#64748b' },
  { name: 'color.rose', color: '#f43f8e' },
  { name: 'color.coral', color: '#ff7a68' },
  { name: 'color.gold', color: '#d4a017' },
  { name: 'color.lime', color: '#84cc16' },
  { name: 'color.mint', color: '#34d399' },
  { name: 'color.sky', color: '#0ea5e9' },
  { name: 'color.indigo', color: '#6366f1' },
  { name: 'color.magenta', color: '#d946ef' },
  { name: 'color.navy', color: '#1e3a8a' },
  { name: 'color.brown', color: '#92602a' },
  { name: 'color.black', color: '#1f2933' },
  { name: 'color.white', color: '#f5f7fa' },
];

export const BASE_PRESETS: readonly ThemePreset[] = [
  { name: 'color.navy', color: DEFAULT_BASE_COLOR },
  { name: 'color.black', color: '#101114' },
  { name: 'color.charcoal', color: '#23262d' },
  { name: 'color.forest', color: '#14211d' },
  { name: 'color.night', color: '#1c1a2b' },
  { name: 'color.midnight', color: '#0b1220' },
  { name: 'color.slate', color: '#2a2f3a' },
  { name: 'color.wine', color: '#2a1720' },
  { name: 'color.brown', color: '#2a211b' },
  { name: 'color.light', color: '#f1f4f8' },
  { name: 'color.paper', color: '#fbf7ee' },
  { name: 'color.mist', color: '#e3e8ef' },
  { name: 'color.white', color: '#ffffff' },
];

type RGB = [number, number, number];

/** '#rgb' / '#rrggbb'(大文字小文字は問わない)を RGB に。不正なら null。 */
export function parseHex(input: string): RGB | null {
  const m = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(input.trim());
  if (!m) return null;
  let h = m[1];
  if (h.length === 3) h = [...h].map((c) => c + c).join('');
  const n = parseInt(h, 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function toHex([r, g, b]: RGB): string {
  return '#' + [r, g, b].map((v) => Math.round(Math.min(255, Math.max(0, v))).toString(16).padStart(2, '0')).join('');
}

/** 保存・表示用に '#rrggbb'(小文字)へ正規化する。不正なら既定色。 */
export function normalizeThemeColor(input: unknown, fallback: string = DEFAULT_THEME_COLOR): string {
  if (typeof input !== 'string') return fallback;
  const rgb = parseHex(input);
  return rgb ? toHex(rgb) : fallback;
}

/** WCAG の相対輝度(0=黒 〜 1=白)。 */
function luminance([r, g, b]: RGB): number {
  const lin = (v: number) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

/** 2色のコントラスト比(1〜21)。 */
export function contrast(a: RGB, b: RGB): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

/** 白い文字で読める最低限のコントラスト比(WCAG の、大きな文字・UI 部品の基準)。 */
const MIN_WHITE_CONTRAST = 3;

/**
 * 背景色 bg の上に置く文字色。白で十分に読めれば白、明るすぎて読めなければ黒。
 * (コントラスト比だけで白と黒を比べると、青や緑のような中間の明るさの色に黒を選んでしまい、見慣れない見た目になるため。)
 */
export function onColor(bg: string): '#ffffff' | '#111111' {
  const rgb = parseHex(bg) ?? parseHex(DEFAULT_THEME_COLOR)!;
  return contrast(rgb, [255, 255, 255]) >= MIN_WHITE_CONTRAST ? '#ffffff' : '#111111';
}

/** color を target 方向へ t(0〜1)だけ寄せる。 */
export function mix(color: string, target: string, t: number): string {
  const a = parseHex(color) ?? [0, 0, 0];
  const b = parseHex(target) ?? [0, 0, 0];
  return toHex([a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]);
}

/** 面の色を作るときに、ベースを文字色の方向へ寄せる割合(背景 → パネル → 濃いパネル / 枠線)。 */
const SURFACE_MIX = { surface: 0.03, surface2: 0.06, surface3: 0.1, border: 0.085 } as const;

/** ベースカラーから、背景・面・枠線・文字色の CSS 変数を作る。暗いベースなら明るい文字、明るいベースなら暗い文字。 */
function baseVars(baseInput: string): Record<string, string> {
  const base = normalizeThemeColor(baseInput, DEFAULT_BASE_COLOR);
  const dark = luminance(parseHex(base)!) < 0.4;
  const fg = dark ? '#e8ecf1' : '#1b2430'; // 文字
  const toward = dark ? '#ffffff' : '#000000'; // 面を、背景から離す向き
  return {
    '--bg': base,
    '--surface': mix(base, toward, SURFACE_MIX.surface),
    '--surface-2': mix(base, toward, SURFACE_MIX.surface2),
    '--surface-3': mix(base, toward, SURFACE_MIX.surface3),
    '--border': mix(base, toward, SURFACE_MIX.border),
    '--text': fg,
    '--text-dim': mix(fg, base, 0.42),
    '--text-watched': mix(fg, base, 0.6),
    '--hover-tint': dark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(0, 0, 0, 0.07)',
  };
}

/** 「新着」リボンの帯の色(Thumb.svelte と揃える)。 */
const RIBBON_BG = '#0c0e14';

/**
 * 文字として使うアクセント色。アクセントそのままでは、背景によっては読みにくい(明るい面に黄色など)ので、
 * 面の色 surface の上で、コントラスト比 4.5 以上になるまで、文字色 fg の方向へ寄せる。
 */
export function readableAccent(accent: string, surface: string, fg: string): string {
  const s = parseHex(surface) ?? [0, 0, 0];
  for (let t = 0; t <= 1.0001; t += 0.1) {
    const c = mix(accent, fg, t);
    if (contrast(parseHex(c)!, s) >= 4.5) return c;
  }
  return fg;
}

/** テーマ(3色)から、CSS 変数の値を作る。 */
export function themeVars(theme: Theme): Record<string, string> {
  const main = normalizeThemeColor(theme.main);
  const accent = normalizeThemeColor(theme.accent, main);
  const onMain = onColor(main);
  const light = onMain === '#ffffff'; // 濃い色のバー → 白い文字、明るい色のバー → 黒い文字
  const bv = baseVars(theme.base);
  const accentFg = readableAccent(accent, bv['--surface-2'], bv['--text']);
  return {
    ...bv,
    '--link': accentFg, // リンク・「最後に再生」・フォーカス枠など、アクセント色の文字
    '--bar': main,
    '--bar-dim': mix(main, '#000000', 0.22),
    '--on-bar': onMain,
    '--bar-hover': light ? 'rgba(255, 255, 255, 0.18)' : 'rgba(0, 0, 0, 0.12)',
    '--bar-overlay': light ? 'rgba(0, 0, 0, 0.22)' : 'rgba(255, 255, 255, 0.4)',
    '--bar-overlay-strong': light ? 'rgba(0, 0, 0, 0.34)' : 'rgba(255, 255, 255, 0.6)',
    '--accent': accent,
    '--accent-hover': mix(accent, '#ffffff', 0.14),
    '--accent-fg': accentFg,
    // 「新着」リボンの文字色は、アクセントカラーに合わせる(暗い帯の上で読める色にする)。「未視聴」バッジの色は変えない。
    '--ribbon-fg': readableAccent(accent, RIBBON_BG, '#ffffff'),
    '--on-accent': onColor(accent),
  };
}

const CACHE_KEY = 'theme';

/** 画面全体にテーマを反映する。あわせて、次回の起動で、最初から同じ色で出せるよう、覚えておく。 */
export function applyTheme(theme: Theme, root: HTMLElement = document.documentElement): void {
  const vars = themeVars(theme);
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, v);
  try {
    localStorage.setItem(CACHE_KEY, JSON.stringify({ base: vars['--bg'], main: vars['--bar'], accent: vars['--accent'] }));
  } catch {
    /* 保存できなくても、色は反映済み(次回の最初のちらつきが出るだけ) */
  }
}

/** 起動直後(設定を読み込む前)に、前回のテーマを適用する。設定の読み込みまで、既定色が一瞬見えるのを防ぐ。 */
export function applyCachedTheme(): void {
  try {
    const raw = localStorage.getItem(CACHE_KEY);
    if (!raw) return;
    const o = JSON.parse(raw) as Partial<Theme>;
    applyTheme({
      base: normalizeThemeColor(o.base, DEFAULT_BASE_COLOR),
      main: normalizeThemeColor(o.main),
      accent: normalizeThemeColor(o.accent, normalizeThemeColor(o.main)),
    });
  } catch {
    /* 無ければ、壊れていれば、既定色のまま */
  }
}

// ---- フォント ----

/** 既定のフォント(style.css の --font の初期値と同じ)。 */
export const DEFAULT_FONT_FAMILY = "'Segoe UI Variable', 'Segoe UI', 'Yu Gothic UI', 'Meiryo UI', system-ui, sans-serif";

/** 保存・表示用にフォント指定を整える(空・不正なら既定値)。 */
export function normalizeFontFamily(input: unknown, fallback: string = DEFAULT_FONT_FAMILY): string {
  return typeof input === 'string' && input.trim() !== '' ? input : fallback;
}

/** 保存できる、選んだことのあるフォント(その他から選んだもの)の上限。 */
export const MAX_SAVED_FONTS = 8;

/** 選んだことのあるフォント名の一覧を整える(空・重複を除き、上限までにする)。 */
export function normalizeSavedFonts(input: unknown): string[] {
  if (!Array.isArray(input)) return [];
  const out: string[] = [];
  for (const f of input) {
    if (typeof f !== 'string' || f.trim() === '' || out.includes(f)) continue;
    out.push(f);
  }
  return out.slice(0, MAX_SAVED_FONTS);
}

/** フォント名を、一覧の先頭に足す(既にあれば先頭へ移す。あふれた古いものは捨てる)。 */
export function addSavedFont(list: readonly string[], family: string): string[] {
  if (family.trim() === '') return [...list];
  return [family, ...list.filter((f) => f !== family)].slice(0, MAX_SAVED_FONTS);
}

const FONT_CACHE_KEY = 'font';

/** 画面全体にフォントを反映する。あわせて、次回の起動で、最初から同じフォントで出せるよう、覚えておく。 */
export function applyFont(fontFamily: string, root: HTMLElement = document.documentElement): void {
  root.style.setProperty('--font', fontFamily);
  try {
    localStorage.setItem(FONT_CACHE_KEY, fontFamily);
  } catch {
    /* 保存できなくても、フォントは反映済み(次回の最初のちらつきが出るだけ) */
  }
}

/** 起動直後(設定を読み込む前)に、前回のフォントを適用する。設定の読み込みまで、既定フォントが一瞬見えるのを防ぐ。 */
export function applyCachedFont(): void {
  try {
    const raw = localStorage.getItem(FONT_CACHE_KEY);
    if (raw) applyFont(raw);
  } catch {
    /* 無ければ、壊れていれば、既定フォントのまま */
  }
}
