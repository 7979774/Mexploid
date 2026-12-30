import { baseName } from './format';
import type { Video } from './types';
import type { SortKey } from './viewSettings';

const collator = new Intl.Collator('ja', { numeric: true, sensitivity: 'base' });

/** 自然順(数字は数値として比較)の文字列比較。「第2話」<「第10話」になる。 */
export function naturalCompare(a: string, b: string): number {
  return collator.compare(a, b);
}

function ts(iso: string): number {
  const t = Date.parse(iso);
  return Number.isNaN(t) ? 0 : t;
}

/**
 * 並べ替えキーの数値・文字列表現。unknown のもの(メタデータ未取得、再生履歴なし)は
 * 昇順・降順のどちらでも末尾に置く。
 */
type Key = { kind: 'num'; v: number; known: boolean } | { kind: 'str'; v: string; known: boolean };

function keyOf(v: Video, key: SortKey): Key {
  switch (key) {
    case 'title':
      return { kind: 'str', v: baseName(v.path), known: true };
    case 'date': {
      const t = ts(v.modifiedAt);
      return { kind: 'num', v: t, known: t > 0 };
    }
    case 'lastPlayed': {
      const t = ts(v.lastPlayedAt);
      return { kind: 'num', v: t, known: t > 0 };
    }
    case 'duration':
      return { kind: 'num', v: v.durationMs, known: v.durationMs > 0 };
    case 'size':
      return { kind: 'num', v: v.sizeBytes, known: v.sizeBytes > 0 };
    case 'resolution':
      return { kind: 'num', v: v.width * v.height, known: v.width > 0 && v.height > 0 };
  }
}

/** 動画の比較関数。同値のときはタイトルの自然順で安定させる。 */
export function compareVideos(key: SortKey, desc: boolean): (a: Video, b: Video) => number {
  const dir = desc ? -1 : 1;
  return (a, b) => {
    const ka = keyOf(a, key);
    const kb = keyOf(b, key);
    if (ka.known !== kb.known) return ka.known ? -1 : 1; // unknown は常に末尾
    let c = 0;
    if (ka.known) {
      c = ka.kind === 'num' && kb.kind === 'num' ? ka.v - kb.v : naturalCompare(String(ka.v), String(kb.v));
    }
    if (c !== 0) return c * dir;
    return naturalCompare(baseName(a.path), baseName(b.path));
  };
}
