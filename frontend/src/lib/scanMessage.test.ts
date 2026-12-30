import { describe, expect, it } from 'vitest';
import { folderRefreshMessage, scanMessage } from './scanMessage';
import type { FolderRefreshed, ScanDone } from './types';

const refreshed = (o: Partial<FolderRefreshed> = {}): FolderRefreshed => ({ dir: 'X:\\動画\\2025', added: 0, removed: 0, error: '', ...o });

describe('folderRefreshMessage', () => {
  it('変更が無ければ、何も出さない', () => {
    expect(folderRefreshMessage(refreshed())).toBeNull();
  });

  it('追加・削除があれば、フォルダ名つきで出す(0 の項目は省く)', () => {
    expect(folderRefreshMessage(refreshed({ added: 2 }))).toEqual({ text: '「2025」を更新しました(追加 2)', kind: 'info' });
    expect(folderRefreshMessage(refreshed({ removed: 1 }))?.text).toBe('「2025」を更新しました(削除 1)');
    expect(folderRefreshMessage(refreshed({ added: 3, removed: 1 }))?.text).toBe('「2025」を更新しました(追加 3 / 削除 1)');
    // フォルダ名が取れないとき(すべての登録フォルダ)は「ホーム」。
    expect(folderRefreshMessage(refreshed({ dir: '', added: 1 }))?.text).toBe('「ホーム」を更新しました(追加 1)');
  });

  it('エラーは、フォルダのパスつきで出す', () => {
    expect(folderRefreshMessage(refreshed({ error: 'フォルダを読めませんでした: 見つかりません' }))).toEqual({
      text: 'フォルダを読めませんでした: 見つかりません\nX:\\動画\\2025',
      kind: 'error',
    });
  });
});

const done = (o: Partial<ScanDone> = {}): ScanDone => ({ added: 0, removed: 0, total: 100, error: '', missingRoots: null, auto: false, periodic: false, ...o });

describe('scanMessage', () => {
  it('手動のスキャンは、変更が無くても結果を出す', () => {
    expect(scanMessage(done())).toEqual({ text: 'スキャン完了: 100 件(追加 0 / 削除 0)', kind: 'info' });
    expect(scanMessage(done({ added: 3, removed: 1 }))?.text).toBe('スキャン完了: 100 件(追加 3 / 削除 1)');
  });

  it('起動時の自動スキャンは、変更が無ければ何も出さない', () => {
    expect(scanMessage(done({ auto: true }))).toBeNull();
  });

  it('起動時の自動スキャンでも、追加・削除があれば出す', () => {
    expect(scanMessage(done({ auto: true, added: 2 }))).toEqual({ text: '起動時のスキャン完了: 100 件(追加 2 / 削除 0)', kind: 'info' });
    expect(scanMessage(done({ auto: true, removed: 1 }))?.kind).toBe('info');
  });

  it('エラーは、自動でも必ず出す(到達できないフォルダの一覧つき)', () => {
    const m = scanMessage(done({ auto: true, error: 'アクセスできないフォルダがあります。', missingRoots: ['Z:\\nas', 'Y:\\usb'] }));
    expect(m?.kind).toBe('error');
    expect(m?.text).toBe('起動時のスキャン: アクセスできないフォルダがあります。\nZ:\\nas\nY:\\usb');
    // 手動のエラーには、接頭辞を付けない。
    expect(scanMessage(done({ error: '失敗しました' }))).toEqual({ text: '失敗しました', kind: 'error' });
  });
});
