import { describe, expect, it } from 'vitest';
import { NavHistory } from './history';

describe('NavHistory', () => {
  it('初期状態では戻れない・進めない', () => {
    const h = new NavHistory<string | null>(null);
    expect(h.current).toBeNull();
    expect(h.canBack).toBe(false);
    expect(h.canForward).toBe(false);
    expect(h.back()).toBeUndefined();
    expect(h.forward()).toBeUndefined();
  });

  it('積んで、戻る・進むができる(null=最上位も値として扱える)', () => {
    const h = new NavHistory<string | null>(null);
    h.push('A');
    h.push('A\\B');
    expect(h.current).toBe('A\\B');
    expect(h.back()).toBe('A');
    expect(h.back()).toBeNull(); // 最上位へ戻る。undefined(=戻れない)と区別できる
    expect(h.back()).toBeUndefined();
    expect(h.forward()).toBe('A');
    expect(h.forward()).toBe('A\\B');
    expect(h.forward()).toBeUndefined();
  });

  it('同じ場所への移動は積まない', () => {
    const h = new NavHistory<string | null>(null);
    h.push('A');
    h.push('A');
    expect(h.back()).toBeNull();
    expect(h.canBack).toBe(false);
  });

  it('戻ったあとに別の場所を開くと、進む履歴は捨てる', () => {
    const h = new NavHistory<string | null>(null);
    h.push('A');
    h.push('B');
    h.back(); // A
    h.push('C');
    expect(h.canForward).toBe(false);
    expect(h.back()).toBe('A');
    expect(h.forward()).toBe('C');
  });

  it('上限を超えたら古いものから捨てる', () => {
    const h = new NavHistory<number>(0, 3);
    [1, 2, 3, 4].forEach((n) => h.push(n));
    expect(h.current).toBe(4);
    expect(h.back()).toBe(3);
    expect(h.back()).toBe(2);
    expect(h.back()).toBeUndefined(); // 0 と 1 は捨てられた
  });
});
