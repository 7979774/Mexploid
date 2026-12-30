import { describe, expect, it } from 'vitest';
import { parsePort } from './webPort';

describe('parsePort', () => {
  it('範囲内の整数はそのまま', () => {
    expect(parsePort(1)).toBe(1);
    expect(parsePort(13579)).toBe(13579);
    expect(parsePort(65535)).toBe(65535);
  });

  it('範囲外・小数・空欄(NaN)は null', () => {
    expect(parsePort(0)).toBeNull();
    expect(parsePort(65536)).toBeNull();
    expect(parsePort(8080.5)).toBeNull();
    expect(parsePort(Number.NaN)).toBeNull();
  });
});
