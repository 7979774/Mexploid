import { describe, expect, it } from 'vitest';
import { gapIndex, isNoopGap, moveItem, verticalGapIndex } from './reorder';

describe('verticalGapIndex', () => {
  // 高さ 20 の項目が縦に3つ(0〜20, 20〜40, 40〜60)
  const boxes = [0, 20, 40].map((top) => ({ left: 0, right: 100, top, bottom: top + 20 }));
  it('項目の中央より上なら手前、下なら後ろのすき間', () => {
    expect(verticalGapIndex(boxes, 5)).toBe(0);
    expect(verticalGapIndex(boxes, 15)).toBe(1);
    expect(verticalGapIndex(boxes, 45)).toBe(2);
    expect(verticalGapIndex(boxes, 55)).toBe(3);
  });
  it('一覧の外は、先頭の前か末尾の後ろ', () => {
    expect(verticalGapIndex(boxes, -10)).toBe(0);
    expect(verticalGapIndex(boxes, 999)).toBe(3);
    expect(verticalGapIndex([], 10)).toBe(0);
  });
});

describe('moveItem', () => {
  const list = ['a', 'b', 'c', 'd'];
  it('後ろへ動かす(すき間の番号は元の並びで数える)', () => {
    expect(moveItem(list, 0, 2)).toEqual(['b', 'a', 'c', 'd']);
    expect(moveItem(list, 0, 4)).toEqual(['b', 'c', 'd', 'a']);
  });
  it('前へ動かす', () => {
    expect(moveItem(list, 3, 0)).toEqual(['d', 'a', 'b', 'c']);
    expect(moveItem(list, 2, 1)).toEqual(['a', 'c', 'b', 'd']);
  });
  it('自分のすぐ前・すぐ後へは、並びが変わらない', () => {
    expect(moveItem(list, 1, 1)).toEqual(list);
    expect(moveItem(list, 1, 2)).toEqual(list);
    expect(isNoopGap(1, 1) && isNoopGap(1, 2)).toBe(true);
    expect(isNoopGap(1, 0) || isNoopGap(1, 3)).toBe(false);
  });
  it('範囲外の番号でも壊れない(元の配列は変えない)', () => {
    expect(moveItem(list, 9, 0)).toEqual(list);
    expect(moveItem(list, 0, 99)).toEqual(['b', 'c', 'd', 'a']);
    expect(list).toEqual(['a', 'b', 'c', 'd']);
  });
});

describe('gapIndex', () => {
  // 1行目に2つ、2行目に1つ(折り返し)。
  const boxes = [
    { left: 0, right: 100, top: 0, bottom: 30 },
    { left: 110, right: 210, top: 0, bottom: 30 },
    { left: 0, right: 100, top: 40, bottom: 70 },
  ];
  it('左半分なら前、右半分なら後', () => {
    expect(gapIndex(boxes, 20, 15)).toBe(0);
    expect(gapIndex(boxes, 80, 15)).toBe(1);
    expect(gapIndex(boxes, 200, 15)).toBe(2);
  });
  it('項目の間のすき間では、近いほうの項目で決める', () => {
    expect(gapIndex(boxes, 104, 15)).toBe(1);
  });
  it('折り返した2行目は、その行の項目で決める', () => {
    expect(gapIndex(boxes, 90, 55)).toBe(3);
  });
  it('どの行にも入らなければ null', () => {
    expect(gapIndex(boxes, 50, 35)).toBeNull();
  });
});
