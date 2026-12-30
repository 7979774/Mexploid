import { describe, expect, it } from 'vitest';
import { continueTarget, nextSibling } from './continue';
import type { Video } from './types';

function vid(path: string, o: Partial<Video> = {}): Video {
  return {
    path, watched: false, lastPlayedAt: '', lastPositionMs: 0, addedAt: '', sizeBytes: 0, modifiedAt: '',
    durationMs: 0, width: 0, height: 0, fps: 0, probed: false, ...o,
  };
}

describe('continueTarget(続きから再生)', () => {
  it('再生履歴がなければ null', () => {
    expect(continueTarget([vid('D:\\a\\1.mkv'), vid('D:\\a\\2.mkv')])).toBeNull();
    expect(continueTarget([])).toBeNull();
  });

  it('最後に再生した動画を返す(フォルダは問わない)', () => {
    const list = [
      vid('D:\\a\\1.mkv', { lastPlayedAt: '2026-01-01T00:00:00Z' }),
      vid('D:\\b\\9.mkv', { lastPlayedAt: '2026-05-01T00:00:00Z' }),
      vid('D:\\c\\2.mkv', { lastPlayedAt: '2026-03-01T00:00:00Z' }),
    ];
    expect(continueTarget(list)?.path).toBe('D:\\b\\9.mkv');
  });

  it('最後に再生した動画が視聴済みなら、続きが無いので null(古い途中の動画があっても出さない)', () => {
    const inProgress = vid('D:\\a\\1.mkv', { lastPositionMs: 60_000, lastPlayedAt: '2026-09-01T00:00:00Z' });
    const watched = vid('D:\\a\\2.mkv', { watched: true, lastPositionMs: 95_000, lastPlayedAt: '2026-09-02T00:00:00Z' });
    expect(continueTarget([inProgress, watched])).toBeNull();
    expect(continueTarget([watched])).toBeNull();
  });

  it('最後に再生した動画が視聴済みでなければ(途中・開いてすぐ閉じた)、それを返す', () => {
    const watched = vid('D:\\a\\2.mkv', { watched: true, lastPlayedAt: '2026-09-02T00:00:00Z' });
    const inProgress = vid('D:\\a\\1.mkv', { lastPositionMs: 60_000, lastPlayedAt: '2026-09-03T00:00:00Z' });
    const opened = vid('D:\\a\\3.mkv', { lastPositionMs: 1000, lastPlayedAt: '2026-09-04T00:00:00Z' });
    expect(continueTarget([watched, inProgress])?.path).toBe('D:\\a\\1.mkv');
    expect(continueTarget([watched, inProgress, opened])?.path).toBe('D:\\a\\3.mkv');
  });

  it('視聴済みの動画を再び再生して途中でやめたら(視聴済みのまま)、出さない。視聴済みを外せば出る', () => {
    const v = vid('D:\\a\\1.mkv', { watched: true, lastPositionMs: 30_000, lastPlayedAt: '2026-09-01T00:00:00Z' });
    expect(continueTarget([v])).toBeNull();
    expect(continueTarget([{ ...v, watched: false }])?.path).toBe('D:\\a\\1.mkv');
  });

  it('日時が読めないものは、再生履歴なしとして扱う', () => {
    const list = [vid('D:\\a\\1.mkv', { lastPlayedAt: 'こわれている' }), vid('D:\\a\\2.mkv', { lastPlayedAt: '2026-01-01T00:00:00Z' })];
    // 日時が読めない 1.mkv は無視され、読める 2.mkv が最後に再生した動画になる。
    expect(continueTarget(list)?.path).toBe('D:\\a\\2.mkv');
    expect(continueTarget([list[0]])).toBeNull();
  });
});

describe('nextSibling(自動で次を再生する)', () => {
  it('同じフォルダの、次(自然順)の動画を返す', () => {
    const list = [vid('D:\\a\\第1話.mkv'), vid('D:\\a\\第2話.mkv'), vid('D:\\a\\第10話.mkv')];
    expect(nextSibling(list, 'D:\\a\\第2話.mkv')?.path).toBe('D:\\a\\第10話.mkv');
  });
  it('次が視聴済みでも、飛ばさずにその動画を返す', () => {
    const list = [vid('D:\\a\\1.mkv'), vid('D:\\a\\2.mkv', { watched: true }), vid('D:\\a\\3.mkv')];
    expect(nextSibling(list, 'D:\\a\\1.mkv')?.path).toBe('D:\\a\\2.mkv');
  });
  it('次が途中まで見た動画でも、そのまま返す', () => {
    const list = [vid('D:\\a\\1.mkv'), vid('D:\\a\\2.mkv', { lastPositionMs: 60_000 })];
    expect(nextSibling(list, 'D:\\a\\1.mkv')?.path).toBe('D:\\a\\2.mkv');
  });
  it('別フォルダの動画は対象にしない', () => {
    const list = [vid('D:\\a\\1.mkv'), vid('D:\\other\\2.mkv')];
    expect(nextSibling(list, 'D:\\a\\1.mkv')).toBeNull();
  });
  it('最後の動画なら null(先頭には戻らない)。一覧に無いパスも null', () => {
    const list = [vid('D:\\a\\1.mkv', { watched: true }), vid('D:\\a\\2.mkv', { watched: true })];
    expect(nextSibling(list, 'D:\\a\\2.mkv')).toBeNull();
    expect(nextSibling(list, 'D:\\a\\無い.mkv')).toBeNull();
  });
});
