/**
 * キーごとに、前回の実行から一定時間が経つまで、次の実行を許さない(フォルダの読み直しや、
 * エラー通知が、短い間に何度も走らないようにする)。時刻は呼び出し側から渡す(テストしやすいように)。
 */
export class Throttle {
  private last = new Map<string, number>();

  /** 実行してよければ true を返し、実行時刻を記録する。まだ間隔が足りなければ false(記録しない)。 */
  allow(key: string, now: number, minMs: number): boolean {
    const t = this.last.get(key);
    if (t !== undefined && now - t < minMs) return false;
    this.last.set(key, now);
    return true;
  }
}
