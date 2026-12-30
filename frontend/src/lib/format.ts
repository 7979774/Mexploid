import { t } from './i18n.svelte';
import type { LivePlayback, Video } from './types';

/** パスの区切りは Windows の `\`(スキャン結果がそのまま入る)。`/` も許容する。 */
export function baseName(path: string): string {
  const i = Math.max(path.lastIndexOf('\\'), path.lastIndexOf('/'));
  return i < 0 ? path : path.slice(i + 1);
}

/** 一覧に出すタイトル(ファイル名)。withExtension が false なら、末尾の拡張子を除く。 */
export function displayTitle(path: string, withExtension: boolean): string {
  const n = baseName(path);
  if (withExtension) return n;
  const i = n.lastIndexOf('.');
  return i <= 0 ? n : n.slice(0, i);
}

export function dirName(path: string): string {
  const i = Math.max(path.lastIndexOf('\\'), path.lastIndexOf('/'));
  return i < 0 ? '' : path.slice(0, i);
}

export function extension(path: string): string {
  const n = baseName(path);
  const i = n.lastIndexOf('.');
  return i <= 0 ? '' : n.slice(i + 1).toLowerCase();
}

/** ミリ秒を「23:00」「1:02:03」に。0 以下は空文字。 */
export function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '';
  const total = Math.floor(ms / 1000);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const ss = String(s).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

export function formatSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let v = bytes;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${i === 0 ? v : v.toFixed(v >= 100 ? 0 : 1)} ${units[i]}`;
}

/** UTC の ISO 文字列をローカル時刻の「2026/09/12 16:20」に。空・不正は空文字。 */
export function formatDateTime(iso: string): string {
  if (!iso) return '';
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const d = new Date(t);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}/${p(d.getMonth() + 1)}/${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** 解像度の表示。1080p / 720p のような呼び名にし、それ以外は「幅×高さ」。 */
export function formatResolution(width: number, height: number): string {
  if (!width || !height) return '';
  const common = [2160, 1440, 1080, 720, 480, 360];
  return common.includes(height) ? `${height}p` : `${width}×${height}`;
}

export function formatFps(fps: number): string {
  if (!fps || fps <= 0) return '';
  // 小数第2位までの末尾の 0 を削る。小数点そのものが残らないよう、点も含めて削る対象にする
  // (例: 24.00 → "24."ではなく"24")。
  return `${Number.isInteger(fps) ? fps : fps.toFixed(2).replace(/\.?0+$/, '')} fps`;
}

/**
 * これ未満の再生位置は「見ていない」のと同じ扱いにする(=途中と呼ばない)。
 * Go 側の再開の閾値(player.MinResumeMs)と同じ値。過去に保存された短い位置が残っていても、
 * 「途中」と表示されたのに次は最初から再生される、という食い違いが起きないようにここでも見る。
 */
export const MIN_RESUME_MS = 5_000;

/** 「NEW」バッジを出す期間(日)。ファイルの更新日時からの経過で決める。 */
export const NEW_WITHIN_DAYS = 14;

/** 表示に使う再生位置。再開できない短い位置は 0。 */
function effectivePosition(lastPositionMs: number): number {
  return lastPositionMs >= MIN_RESUME_MS ? lastPositionMs : 0;
}

/** 視聴状態: 0=未視聴, 1=途中, 2=視聴済み。 */
export function statusOf(v: Pick<Video, 'watched' | 'lastPositionMs'>): 0 | 1 | 2 {
  if (v.watched) return 2;
  return effectivePosition(v.lastPositionMs) > 0 ? 1 : 0;
}

/**
 * 「NEW」(新着)かどうか: 未視聴で、ファイルの更新日時が NEW_WITHIN_DAYS 日以内。
 * 追加日(addedAt)は使わない: 初回スキャンで全動画が「いま追加」になり、全部 NEW になってしまうため。
 * 更新日時が不明(未取得・不正)なものは NEW にしない。未来の日時(時計ずれ)は新着として扱う。
 */
export function isNew(v: Pick<Video, 'watched' | 'lastPositionMs' | 'modifiedAt'>, now: number = Date.now()): boolean {
  if (statusOf(v) !== 0) return false;
  const t = Date.parse(v.modifiedAt);
  if (Number.isNaN(t)) return false;
  return now - t <= NEW_WITHIN_DAYS * 24 * 60 * 60 * 1000;
}

export type WatchKind = 'unwatched' | 'inProgress' | 'watched';

export interface WatchInfo {
  kind: WatchKind;
  /** 説明的なラベル(「未視聴」「途中 52%」「視聴済み」)。ツールチップなどに使う。 */
  label: string;
  /** アイコンと並べて出す、短いラベル(視聴済み・未視聴は空。アイコンの形(チェック・空の丸)で
   * 分かるので、文字は繰り返さない。途中だけ割合を出す)。 */
  shortLabel: string;
  /** 途中の進み具合(1〜99)。長さが分からないとき、途中以外は 0。視聴済みは 100。 */
  percent: number;
}

/** 視聴状況を、色・バッジ・ラベルで見せるための情報にまとめる。 */
export function watchInfo(v: Pick<Video, 'watched' | 'lastPositionMs' | 'durationMs'>): WatchInfo {
  if (v.watched) return { kind: 'watched', label: t('watch.watched'), shortLabel: '', percent: 100 };
  const pos = effectivePosition(v.lastPositionMs);
  if (pos > 0) {
    const percent = v.durationMs > 0 ? Math.min(99, Math.max(1, Math.round((pos / v.durationMs) * 100))) : 0;
    const short = percent > 0 ? `${percent}%` : '';
    return { kind: 'inProgress', label: percent > 0 ? t('watch.inProgressPercent', { percent }) : t('watch.inProgress'), shortLabel: short, percent };
  }
  return { kind: 'unwatched', label: t('watch.unwatched'), shortLabel: '', percent: 0 };
}

/**
 * 視聴済みの動画で、実際に見た位置の割合(1〜100)。サムネイルに、視聴済みでも参考として
 * どこまで再生したかを表示するために使う(未視聴・途中のものは 0。バッジ自体は変えない)。
 * 位置が無い(手動で視聴済みにしただけ等)・長さ不明なら 0(0 のときは表示しない)。
 */
export function watchedPositionPercent(v: Pick<Video, 'watched' | 'lastPositionMs' | 'durationMs'>): number {
  if (!v.watched) return 0;
  const pos = effectivePosition(v.lastPositionMs);
  if (pos <= 0 || v.durationMs <= 0) return 0;
  return Math.min(100, Math.max(1, Math.round((pos / v.durationMs) * 100)));
}

/** 「続きから 12:34」の表示。途中のものだけ。 */
export function resumeLabel(v: Pick<Video, 'watched' | 'lastPositionMs'>): string {
  const pos = effectivePosition(v.lastPositionMs);
  if (v.watched || pos <= 0) return '';
  return t('watch.resumeFrom', { time: formatDuration(pos) || '0:00' });
}

/** 時計表示(常に2桁): 「00:10」「24:00」「1:02:03」。負・不正は「00:00」。 */
function formatClock(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) ms = 0;
  const total = Math.floor(ms / 1000);
  const h = Math.floor(total / 3600);
  const m = String(Math.floor((total % 3600) / 60)).padStart(2, '0');
  const s = String(total % 60).padStart(2, '0');
  return h > 0 ? `${h}:${m}:${s}` : `${m}:${s}`;
}

/** 再生中バッジの下に出す、現在位置と長さの表示。「00:10 / 24:00」。長さが不明なら位置だけ。 */
export function livePositionLabel(positionMs: number, durationMs: number): string {
  const pos = formatClock(positionMs);
  return durationMs > 0 ? `${pos} / ${formatClock(durationMs)}` : pos;
}

/**
 * live がこの動画のものなら、再生中の位置で lastPositionMs を上書きした動画を返す(視聴済み・
 * 長さなど、他の項目はそのまま)。一覧(videos)自体は触らず、表示のときだけ差し替えるための関数。
 * 別の動画の live や、live が無ければ、v をそのまま返す。
 */
export function withLivePosition<T extends Pick<Video, 'path' | 'lastPositionMs'>>(v: T, live: LivePlayback | null): T {
  if (!live || live.path !== v.path) return v;
  return { ...v, lastPositionMs: live.positionMs };
}

/**
 * 一覧の行・カードで、動画1件分の「表示用の状態」をまとめて計算する(FileRow・GridCard で共通)。
 *  - displayVideo: 再生中ならその位置で上書きした動画(視聴状況の判定・サムネイルに使う)。
 *  - info: 視聴状況(色・バッジ・ラベル)。
 *  - liveHere: この行がいま再生中のものなら、その live をそのまま返す(再生中バッジの表示に使う)。
 */
export function liveDisplay(video: Video, live: LivePlayback | null): { displayVideo: Video; info: WatchInfo; liveHere: LivePlayback | null } {
  const displayVideo = withLivePosition(video, live);
  return { displayVideo, info: watchInfo(displayVideo), liveHere: live && live.path === video.path ? live : null };
}
