import { dirName } from './format';
import { compareVideos } from './sort';
import type { Video } from './types';

function playedAt(v: Video): number {
  const t = Date.parse(v.lastPlayedAt);
  return Number.isNaN(t) ? 0 : t;
}

/**
 * path と同じフォルダで、タイトルの自然順でその次にあたる動画。視聴状態は問わない(無ければ null)。
 * 自動再生で使う。
 */
export function nextSibling(videos: readonly Video[], path: string): Video | null {
  const dir = dirName(path).toLowerCase();
  const siblings = videos.filter((v) => dirName(v.path).toLowerCase() === dir).sort(compareVideos('title', false));
  const i = siblings.findIndex((v) => v.path === path);
  return i < 0 ? null : (siblings[i + 1] ?? null);
}

/**
 * 「続きから再生」ボタンの対象: 最後に再生した動画。ただし、それを見終えている(視聴済み)ときは、
 * 続きが無いので null(ボタンを出さない)。再生履歴がなければ null。
 * 再生すると、保存してある位置(5 秒以上あれば)から再開する(Go 側 resumePosition)。
 */
export function continueTarget(videos: readonly Video[]): Video | null {
  let last: Video | null = null;
  for (const v of videos) {
    const t = playedAt(v);
    if (t === 0) continue;
    if (!last || t > playedAt(last)) last = v;
  }
  return last && !last.watched ? last : null;
}
