import { describe, expect, it } from 'vitest';
import { t } from './i18n.svelte';
import {
  clampInterval,
  isSavableEntry,
  isValidTime,
  MAX_INTERVAL_MINUTES,
  MIN_INTERVAL_MINUTES,
  newEntry,
  scheduleFromBackend,
  toggleDay,
  toSavable,
  WEEKDAYS,
} from './scanSchedule';
import { allowScanToast, PERIODIC_ERROR_TOAST_MS, scanMessage } from './scanMessage';
import { Throttle } from './throttle';
import type { ScanDone, ScanSchedule } from './types';

describe('時刻の形式', () => {
  it('HH:MM(24 時間)だけが正しい', () => {
    for (const ok of ['00:00', '03:00', '3:05', '12:30', '23:59']) expect(isValidTime(ok), ok).toBe(true);
    for (const ng of ['', '24:00', '12:60', '1230', '12:5', 'あ', '12:30:00', ' 12:30']) expect(isValidTime(ng), ng).toBe(false);
  });
});

describe('曜日', () => {
  it('画面は月曜はじまりで、値は日曜=0 … 土曜=6(Go の time.Weekday と同じ)', () => {
    expect(WEEKDAYS.map((w) => t(w.label)).join('')).toBe('月火水木金土日');
    expect(WEEKDAYS.map((w) => w.value)).toEqual([1, 2, 3, 4, 5, 6, 0]);
  });
  it('toggleDay: 無ければ足し、あれば外す。結果は昇順で、元の配列は変えない', () => {
    const src = [1, 3];
    expect(toggleDay(src, 0)).toEqual([0, 1, 3]);
    expect(toggleDay(src, 3)).toEqual([1]);
    expect(toggleDay([2], 2)).toEqual([]);
    expect(src).toEqual([1, 3]);
  });
});

describe('入力の範囲', () => {
  it('間隔は 5〜1440 の整数(短い値は 5 分)。数値でなければ 60', () => {
    expect(clampInterval(1)).toBe(MIN_INTERVAL_MINUTES);
    expect(clampInterval(4)).toBe(5);
    expect(clampInterval(30)).toBe(30);
    expect(clampInterval(30.4)).toBe(30);
    expect(clampInterval(99999)).toBe(MAX_INTERVAL_MINUTES);
    expect(clampInterval(NaN)).toBe(60);
    expect(clampInterval(undefined)).toBe(60);
  });
});

describe('バックエンドの設定を画面の型にする', () => {
  it('方式は interval / times だけ通し、それ以外は行わない。時刻の行はコピーする', () => {
    const src = { mode: 'times', intervalMinutes: 30, times: [{ days: [1], time: '03:00' }] };
    const got = scheduleFromBackend(src);
    expect(got).toEqual({ mode: 'times', intervalMinutes: 30, times: [{ days: [1], time: '03:00' }] });
    got.times[0].days.push(2);
    expect(src.times[0].days).toEqual([1]); // 元を書き換えない
    expect(scheduleFromBackend({ mode: 'interval', intervalMinutes: 5, times: [] }).mode).toBe('interval');
    expect(scheduleFromBackend({ mode: 'bogus', intervalMinutes: 5, times: [] }).mode).toBe('off');
  });
  it('時刻の行が null(Go の空の配列が null で届いたとき)でも、空の配列にする', () => {
    expect(scheduleFromBackend({ mode: 'off', intervalMinutes: 60, times: null }).times).toEqual([]);
  });
});

describe('時刻指定の行', () => {
  it('新しい行は、毎日 03:00', () => {
    expect(newEntry()).toEqual({ days: [0, 1, 2, 3, 4, 5, 6], time: '03:00' });
    expect(newEntry().days).not.toBe(newEntry().days); // 呼ぶたびに別の配列
  });
  it('曜日が1つ以上あり、時刻が正しい行だけが保存できる', () => {
    expect(isSavableEntry({ days: [1], time: '03:00' })).toBe(true);
    expect(isSavableEntry({ days: [], time: '03:00' })).toBe(false);
    expect(isSavableEntry({ days: [1], time: '' })).toBe(false);
  });
  it('toSavable: 保存できない行は除き、間隔は丸める。編集中の内容は書き換えない', () => {
    const draft: ScanSchedule = {
      mode: 'times',
      intervalMinutes: 2,
      times: [
        { days: [1], time: '03:00' },
        { days: [], time: '04:00' },
        { days: [2], time: '' },
      ],
    };
    const saved = toSavable(draft);
    expect(saved).toEqual({ mode: 'times', intervalMinutes: 5, times: [{ days: [1], time: '03:00' }] });
    expect(draft.times).toHaveLength(3);
    saved.times[0].days.push(9);
    expect(draft.times[0].days).toEqual([1]); // 配列を共有しない
  });
});

const done = (o: Partial<ScanDone> = {}): ScanDone => ({
  added: 0, removed: 0, total: 5, error: '', missingRoots: null, auto: false, periodic: false, ...o,
});

describe('定期スキャンの通知', () => {
  it('変更が無い自動スキャン(起動時・定期とも)は、何も出さない', () => {
    expect(scanMessage(done({ auto: true }))).toBeNull();
    expect(scanMessage(done({ auto: true, periodic: true }))).toBeNull();
  });
  it('定期スキャンで変更があれば「定期スキャン」と出す。起動時は「起動時のスキャン」、手動は「スキャン」', () => {
    expect(scanMessage(done({ auto: true, periodic: true, added: 2 }))?.text).toBe('定期スキャン完了: 5 件(追加 2 / 削除 0)');
    expect(scanMessage(done({ auto: true, added: 2 }))?.text).toBe('起動時のスキャン完了: 5 件(追加 2 / 削除 0)');
    expect(scanMessage(done({ added: 2 }))?.text).toBe('スキャン完了: 5 件(追加 2 / 削除 0)');
  });
  it('定期スキャンのエラーにも、ラベルが付く', () => {
    const m = scanMessage(done({ auto: true, periodic: true, error: 'アクセスできません', missingRoots: ['Z:\\nas'] }));
    expect(m).toEqual({ text: '定期スキャン: アクセスできません\nZ:\\nas', kind: 'error' });
  });

  const err = (o: Partial<ScanDone> = {}) => done({ error: '失敗', ...o });
  it('定期スキャンのエラーは、30 分に1回まで', () => {
    const t = new Throttle();
    const start = 1_000_000;
    expect(allowScanToast(err({ auto: true, periodic: true }), t, start)).toBe(true);
    expect(allowScanToast(err({ auto: true, periodic: true }), t, start + PERIODIC_ERROR_TOAST_MS - 1)).toBe(false);
    expect(allowScanToast(err({ auto: true, periodic: true }), t, start + PERIODIC_ERROR_TOAST_MS)).toBe(true);
  });
  it('手動・起動時のエラーと、定期スキャンの成功の通知は、間引かない', () => {
    const t = new Throttle();
    for (let i = 0; i < 3; i++) {
      expect(allowScanToast(err(), t, 1000 + i), '手動').toBe(true);
      expect(allowScanToast(err({ auto: true }), t, 1000 + i), '起動時').toBe(true);
      expect(allowScanToast(done({ auto: true, periodic: true, added: 1 }), t, 1000 + i), '定期の成功').toBe(true);
    }
  });
  it('定期スキャンのエラーの間引きは、他の通知の間引きに影響しない', () => {
    const t = new Throttle();
    expect(allowScanToast(err({ auto: true, periodic: true }), t, 1000)).toBe(true);
    expect(allowScanToast(err(), t, 1001)).toBe(true);
    expect(allowScanToast(err({ auto: true, periodic: true }), t, 1002)).toBe(false);
  });
});
