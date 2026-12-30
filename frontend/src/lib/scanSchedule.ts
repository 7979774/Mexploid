// 定期スキャンの設定画面で使う、画面に依存しないロジック。
// 数値の範囲は Go 側(app_schedule.go)と同じ。Go 側でも整えるので、ここは画面の入力を整えるためのもの。
import type { MessageKey } from './messages';
import type { ScanSchedule, ScanScheduleEntry } from './types';

export const MIN_INTERVAL_MINUTES = 5;
export const MAX_INTERVAL_MINUTES = 1440;
export const DEFAULT_INTERVAL_MINUTES = 60;
export const MAX_SCHEDULE_ENTRIES = 20;

/** 画面に並べる曜日の順(月曜はじまり)。value は Go の time.Weekday と同じ(日曜=0)。label は文言のキー。 */
export const WEEKDAYS: readonly { value: number; label: MessageKey }[] = [
  { value: 1, label: 'weekday.1' },
  { value: 2, label: 'weekday.2' },
  { value: 3, label: 'weekday.3' },
  { value: 4, label: 'weekday.4' },
  { value: 5, label: 'weekday.5' },
  { value: 6, label: 'weekday.6' },
  { value: 0, label: 'weekday.0' },
];

/** バックエンドから受け取った定期スキャンの設定(方式は文字列)を、画面の型にする。未知の方式は「行わない」。 */
export function scheduleFromBackend(b: {
  mode: string;
  intervalMinutes: number;
  times: { days: number[]; time: string }[] | null;
}): ScanSchedule {
  return {
    mode: b.mode === 'interval' || b.mode === 'times' ? b.mode : 'off',
    intervalMinutes: b.intervalMinutes,
    times: (b.times ?? []).map((e) => ({ days: [...e.days], time: e.time })),
  };
}

/** 時刻指定の新しい行の既定値: 毎日 03:00。 */
export function newEntry(): ScanScheduleEntry {
  return { days: [0, 1, 2, 3, 4, 5, 6], time: '03:00' };
}

/** "HH:MM"(24 時間)として正しいか。 */
export function isValidTime(s: string): boolean {
  return /^([01]?\d|2[0-3]):[0-5]\d$/.test(s);
}

/** 曜日の選択を切り替える(あれば外し、無ければ足す)。結果は曜日の値の昇順。元の配列は変えない。 */
export function toggleDay(days: readonly number[], day: number): number[] {
  const next = days.includes(day) ? days.filter((d) => d !== day) : [...days, day];
  return next.sort((a, b) => a - b);
}

/** 行が保存できる状態か(曜日が1つ以上あり、時刻が正しい)。 */
export function isSavableEntry(e: ScanScheduleEntry): boolean {
  return e.days.length > 0 && isValidTime(e.time);
}

/** 間隔(分)を、使える範囲の整数にする。数値でなければ既定値。 */
export function clampInterval(v: unknown): number {
  if (typeof v !== 'number' || !Number.isFinite(v)) return DEFAULT_INTERVAL_MINUTES;
  return Math.min(MAX_INTERVAL_MINUTES, Math.max(MIN_INTERVAL_MINUTES, Math.round(v)));
}

/**
 * 編集中の設定から、保存する設定を作る。保存できない行(曜日が空・時刻が正しくない)は除く。
 * 編集中の画面には、その行を残したまま(曜日を選び直せるように)、保存にだけ入れない。
 */
export function toSavable(draft: ScanSchedule): ScanSchedule {
  return {
    mode: draft.mode,
    intervalMinutes: clampInterval(draft.intervalMinutes),
    times: draft.times.filter(isSavableEntry).map((e) => ({ days: [...e.days], time: e.time })),
  };
}
