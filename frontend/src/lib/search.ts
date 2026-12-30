// 検索語の解析と判定。画面に依存しない。
//
// 書き方:
//   ホテル 第1       … スペース(全角も可)区切りは AND。すべての語に一致する動画だけ。
//   ホテル -第10     … 語の前に - を付けると NOT。その語に一致する動画は除く。
//   "第1 話"         … 引用符で囲むと、空白を含む1つの語になる。
//   "-10"            … 引用符で始めると、先頭の - も文字として探す(NOT にならない)。
// 各語は、ファイル名か、直下の親フォルダ名のどちらかに(大文字小文字を区別せず)部分一致すればヒットとする。

import { baseName, dirName } from './format';
import type { Video } from './types';

export interface SearchQuery {
  /** すべてに一致する必要がある語(小文字)。 */
  include: string[];
  /** どれか1つでも一致したら除く語(小文字)。 */
  exclude: string[];
}

const isSpace = (c: string): boolean => /\s/.test(c); // 全角スペース(U+3000)も含む

/**
 * 検索語を、AND の語と NOT の語に分ける。
 * 入力途中の形(閉じていない引用符、- だけ)でも例外にせず、読める範囲で解釈する:
 * 閉じていない引用符は、末尾までを1つの語とし、- だけの語や空の語は無視する。
 */
export function parseSearch(input: string): SearchQuery {
  const query: SearchQuery = { include: [], exclude: [] };
  let i = 0;
  while (i < input.length) {
    if (isSpace(input[i])) {
      i++;
      continue;
    }
    // 語の先頭の - だけが NOT の印(語の途中の - は、ふつうの文字)。
    let negate = false;
    if (input[i] === '-') {
      negate = true;
      i++;
    }
    let term = '';
    let quoted = false;
    for (; i < input.length; i++) {
      const c = input[i];
      if (c === '"') {
        quoted = !quoted;
      } else if (!quoted && isSpace(c)) {
        break;
      } else {
        term += c;
      }
    }
    term = term.toLowerCase();
    if (term !== '') (negate ? query.exclude : query.include).push(term);
  }
  return query;
}

/** 動画が検索にヒットするか。語が1つも無いときは、すべてヒットする。 */
export function matchesSearch(v: Video, q: SearchQuery): boolean {
  if (q.include.length === 0 && q.exclude.length === 0) return true;
  const fields = [baseName(v.path).toLowerCase(), baseName(dirName(v.path)).toLowerCase()];
  const hit = (term: string): boolean => fields.some((f) => f.includes(term));
  return q.include.every(hit) && !q.exclude.some(hit);
}
