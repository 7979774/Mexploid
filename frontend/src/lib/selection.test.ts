import { describe, expect, it } from 'vitest';
import { nextSelection } from './selection';

const NONE = { toggle: false, range: false };
const CTRL = { toggle: true, range: false };
const SHIFT = { toggle: false, range: true };

describe('nextSelection', () => {
  it('修飾キー無し: その1件だけを選ぶ(既存の選択は捨てる)', () => {
    const r = nextSelection(new Set(['a', 'b']), 'a', 'c', NONE, ['a', 'b', 'c']);
    expect(r.selected).toEqual(new Set(['c']));
    expect(r.anchor).toBe('c');
  });

  it('Ctrl: クリックした分だけ足す/外す(トグル)。基準はクリックした行に動く', () => {
    const added = nextSelection(new Set(['a']), 'a', 'b', CTRL, ['a', 'b', 'c']);
    expect(added.selected).toEqual(new Set(['a', 'b']));
    expect(added.anchor).toBe('b');

    const removed = nextSelection(new Set(['a', 'b']), 'b', 'a', CTRL, ['a', 'b', 'c']);
    expect(removed.selected).toEqual(new Set(['b']));
    expect(removed.anchor).toBe('a');
  });

  it('Shift: 基準から order の並びでの範囲を選ぶ。前後どちら向きでも、基準は動かさない', () => {
    const forward = nextSelection(new Set(), 'a', 'c', SHIFT, ['a', 'b', 'c', 'd']);
    expect(forward.selected).toEqual(new Set(['a', 'b', 'c']));
    expect(forward.anchor).toBe('a');

    const backward = nextSelection(new Set(), 'c', 'a', SHIFT, ['a', 'b', 'c', 'd']);
    expect(backward.selected).toEqual(new Set(['a', 'b', 'c']));
    expect(backward.anchor).toBe('c');
  });

  it('Shift でも、それまでの範囲選択は置き換わる(足し算にはならない)', () => {
    const r = nextSelection(new Set(['x', 'y']), 'a', 'b', SHIFT, ['a', 'b', 'c']);
    expect(r.selected).toEqual(new Set(['a', 'b']));
  });

  it('Shift で基準が無い、または order に見つからなければ、その1件だけを選ぶ', () => {
    const noAnchor = nextSelection(new Set(['x']), null, 'b', SHIFT, ['a', 'b', 'c']);
    expect(noAnchor.selected).toEqual(new Set(['b']));
    expect(noAnchor.anchor).toBe('b');

    const stalePath = nextSelection(new Set(), 'z', 'b', SHIFT, ['a', 'b', 'c']); // 'z' はもう一覧に無い
    expect(stalePath.selected).toEqual(new Set(['b']));
    expect(stalePath.anchor).toBe('b');
  });
});
