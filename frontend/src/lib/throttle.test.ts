import { describe, expect, it } from 'vitest';
import { Throttle } from './throttle';

describe('Throttle', () => {
  it('初回は許可し、間隔が足りない間は拒否し、経過後にまた許可する', () => {
    const t = new Throttle();
    expect(t.allow('a', 1000, 3000)).toBe(true);
    expect(t.allow('a', 2000, 3000)).toBe(false);
    expect(t.allow('a', 3999, 3000)).toBe(false);
    expect(t.allow('a', 4000, 3000)).toBe(true); // ちょうど間隔が経ったら許可
    expect(t.allow('a', 4500, 3000)).toBe(false);
  });

  it('拒否した呼び出しは、基準時刻を更新しない(連打しても、いつかは通る)', () => {
    const t = new Throttle();
    t.allow('a', 0, 1000);
    for (let now = 100; now < 1000; now += 100) expect(t.allow('a', now, 1000)).toBe(false);
    expect(t.allow('a', 1000, 1000)).toBe(true);
  });

  it('キーごとに独立している', () => {
    const t = new Throttle();
    expect(t.allow('a', 0, 1000)).toBe(true);
    expect(t.allow('b', 10, 1000)).toBe(true);
    expect(t.allow('a', 20, 1000)).toBe(false);
  });
});
