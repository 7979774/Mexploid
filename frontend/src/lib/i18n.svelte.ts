// 画面の言語(日本語・英語)の切り替え。文言そのものは messages.ts にある。
import { messages, type MessageKey } from './messages';

export type Lang = 'ja' | 'en';
/** 設定値。auto は OS(WebView2)の言語に合わせる。 */
export type LanguageSetting = 'auto' | Lang;
export const LANGUAGE_SETTINGS: readonly LanguageSetting[] = ['auto', 'ja', 'en'];
/** 言語の名前。どの言語で表示していても読めるよう、その言語自身の表記にする。 */
export const LANGUAGE_NAMES: Record<Lang, string> = { ja: '日本語', en: 'English' };

const CACHE_KEY = 'mexploid.lang';

// テンプレートや $derived の中で t() を呼ぶと、言語を変えたときに表示が作り直される。
let current = $state<Lang>('ja');

/** 設定値を、実際に使う言語にする。auto(や不正な値)は、日本語の環境なら日本語、それ以外は英語。 */
export function resolveLanguage(setting: string, envLang: string): Lang {
  if (setting === 'ja' || setting === 'en') return setting;
  return envLang.toLowerCase().startsWith('ja') ? 'ja' : 'en';
}

export function language(): Lang {
  return current;
}

/** 言語を切り替える。次の起動で最初から同じ言語で描けるよう、覚えておく。 */
export function setLanguage(lang: Lang): void {
  current = lang;
  if (typeof document !== 'undefined') document.documentElement.lang = lang;
  try {
    localStorage.setItem(CACHE_KEY, lang);
  } catch {
    /* 覚えられなくても、設定を読み込んだ時点で正しい言語になる */
  }
}

/** 設定(DB)を読み込む前に、前回の言語を当てる。初めてなら環境の言語に合わせる。 */
export function applyCachedLanguage(): void {
  let cached: string | null = null;
  try {
    cached = localStorage.getItem(CACHE_KEY);
  } catch {
    /* 読めなければ環境の言語に合わせる */
  }
  setLanguage(resolveLanguage(cached ?? 'auto', navigator.language));
}

/**
 * key の文言を、いまの言語で返す。{name} は params の値で置き換える。
 * 英語で params.n が 1 のときは、単数形(enOne)があればそれを使う。
 */
export function t(key: MessageKey, params?: Record<string, string | number>): string {
  const m: { ja: string; en: string; enOne?: string } = messages[key];
  let s = current === 'ja' ? m.ja : params?.n === 1 && m.enOne ? m.enOne : m.en;
  if (params) s = s.replace(/\{(\w+)\}/g, (all, name: string) => (name in params ? String(params[name]) : all));
  return s;
}
