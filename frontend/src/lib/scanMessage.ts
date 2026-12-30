import { baseName } from './format';
import { t } from './i18n.svelte';
import type { Throttle } from './throttle';
import { homeLabel } from './tree';
import type { FolderRefreshed, ScanDone } from './types';

export interface ScanMessage {
  text: string;
  kind: 'info' | 'error';
}

/**
 * フォルダの読み直しの通知文。変更が無ければ何も出さない(フォルダを開くたびに、うるさくならないように)。
 * 読めなかったとき(NAS の未接続など)は、エラーとして出す。
 */
export function folderRefreshMessage(r: FolderRefreshed): ScanMessage | null {
  if (r.error) return { text: r.dir ? `${r.error}\n${r.dir}` : r.error, kind: 'error' };
  if (r.added === 0 && r.removed === 0) return null;
  const parts: string[] = [];
  if (r.added > 0) parts.push(t('scan.added', { n: r.added }));
  if (r.removed > 0) parts.push(t('scan.removed', { n: r.removed }));
  return { text: t('scan.folderUpdated', { name: baseName(r.dir) || homeLabel(), changes: parts.join(' / ') }), kind: 'info' };
}

/**
 * スキャン完了の通知文を決める。出さないとき(null)もある。
 *  - エラー(到達できないフォルダなど)は、手動でも自動でも必ず出す(定期スキャンの続けての出しすぎは allowScanToast で間引く)。
 *  - 起動時・定期の自動スキャンで、変更が無かったときは、何も出さない(毎回の起動や定期の実行で、うるさくならないように)。
 */
export function scanMessage(d: ScanDone): ScanMessage | null {
  const label = t(d.periodic ? 'scan.kind.periodic' : d.auto ? 'scan.kind.startup' : 'scan.kind.manual');
  if (d.error) {
    const roots = d.missingRoots?.length ? `\n${d.missingRoots.join('\n')}` : '';
    return { text: `${d.auto ? `${label}: ` : ''}${d.error}${roots}`, kind: 'error' };
  }
  if (d.auto && d.added === 0 && d.removed === 0) return null;
  return { text: t('scan.done', { kind: label, total: d.total, added: d.added, removed: d.removed }), kind: 'info' };
}

/** 定期スキャンのエラーを、続けて通知する最短の間隔(ms)。NAS が未接続のままだと、毎回同じエラーが出てしまうため。 */
export const PERIODIC_ERROR_TOAST_MS = 30 * 60 * 1000;

/**
 * 通知を出してよいか。定期スキャンのエラーだけ、PERIODIC_ERROR_TOAST_MS に1回までに間引く。
 * 手動・起動時のスキャンの通知と、定期スキャンの成功の通知は、常に出してよい。
 */
export function allowScanToast(d: ScanDone, throttle: Throttle, now: number): boolean {
  if (!d.periodic || !d.error) return true;
  return throttle.allow('periodic-scan-error', now, PERIODIC_ERROR_TOAST_MS);
}
