// MPC-BE の Web Interface のポート(Go 側の player.DefaultWebPort / ValidWebPort と同じ値)。

export const DEFAULT_WEB_PORT = 13579;
export const MIN_WEB_PORT = 1;
export const MAX_WEB_PORT = 65535;

/** 入力欄の値をポート番号として読む。整数で範囲内ならその値、そうでなければ null。 */
export function parsePort(v: number): number | null {
  return Number.isInteger(v) && v >= MIN_WEB_PORT && v <= MAX_WEB_PORT ? v : null;
}
