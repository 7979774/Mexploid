// 開発サーバー(ブラウザ単体)で画面を確認するためのモック。Wails の中では使われない。
import type { Api } from './api';
import { baseName } from './format';
import type { Settings, Video } from './types';
import { DEFAULT_WEB_PORT, MAX_WEB_PORT, MIN_WEB_PORT, parsePort } from './webPort';

const ROOT = 'X:\\動画';

// 決定的な疑似乱数(表示が毎回同じになるように)。
function rng(seed: number): () => number {
  let s = seed >>> 0;
  return () => {
    s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
    return s / 0x100000000;
  };
}

function makeLibrary(): Video[] {
  const r = rng(42);
  const out: Video[] = [];
  const shows: Record<string, string[]> = {
    '2025\\25Q2': ['星降る喫茶店', '魔法事務所の日常', '放課後ロケット部'],
    '2025\\25Q3': ['北の灯台守', '月面図書館'],
    '2025\\25Q1': ['時計塔の探偵'],
    '2024\\24Q4': ['海辺の郵便屋'],
    '2023\\23Q1': ['ガレージバンド日記'],
    '2020': [],
  };
  const eps = (n: number) => Array.from({ length: n }, (_, i) => i + 1);
  let id = 0;
  for (const [season, list] of Object.entries(shows)) {
    for (const title of list) {
      const n = 12 + Math.floor(r() * 2);
      for (const e of eps(n)) {
        const num = String(e).padStart(2, '0');
        const name = `${season.slice(-4).replace('\\', '')}-${num}_${title} 第${num}話 「サブタイトル${e}」[1080p].mkv`;
        const watched = e <= 4;
        const inProgress = e === 5 && id % 2 === 0;
        out.push({
          path: `${ROOT}\\${season}\\${title}\\${name}`,
          watched,
          lastPlayedAt: watched || inProgress ? new Date(Date.UTC(2026, 8, 1 + (id % 20), 10, e)).toISOString() : '',
          lastPositionMs: inProgress ? 421_000 : 0,
          addedAt: '2026-08-01T00:00:00Z',
          sizeBytes: Math.floor(600e6 + r() * 900e6),
          // 終盤の話数は「最近追加された未視聴」(NEW の対象)、それ以前は古いファイルにする。
          modifiedAt: e >= 11 ? new Date(Date.now() - (e - 10) * 86_400_000).toISOString() : new Date(Date.UTC(2026, 3, 1 + e, 12)).toISOString(),
          durationMs: 1_380_000 + Math.floor(r() * 60_000),
          width: 1920,
          height: 1080,
          fps: 23.98,
          probed: true,
        });
        id++;
      }
    }
  }
  out.push({ ...out[0], path: `${ROOT}\\2020\\単発ムービー.mp4`, watched: false, lastPlayedAt: '', lastPositionMs: 0, durationMs: 5_400_000, width: 1280, height: 720, fps: 30 });
  out.push({ ...out[0], path: `${ROOT}\\未取得.mp4`, watched: false, lastPlayedAt: '', lastPositionMs: 0, durationMs: 0, width: 0, height: 0, fps: 0, probed: false });
  return out.sort((a, b) => a.path.localeCompare(b.path));
}

function svgThumb(title: string, hue: number): string {
  const label = baseName(title).slice(0, 14).replace(/[<&>"]/g, '');
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1">` +
    `<stop offset="0" stop-color="hsl(${hue},45%,32%)"/><stop offset="1" stop-color="hsl(${(hue + 50) % 360},50%,18%)"/></linearGradient></defs>` +
    `<rect width="320" height="180" fill="url(#g)"/><text x="16" y="164" fill="white" fill-opacity=".55" font-size="16" font-family="sans-serif">${label}</text></svg>`;
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
}

export function createMockApi(): Api {
  let videos = makeLibrary();
  let roots = [ROOT];
  const rootNames: Record<string, string> = {};
  let viewJson = '';
  const settings: Settings = {
    playerPath: 'C:\\Program Files\\MPC-BE\\mpc-be64.exe',
    webPort: DEFAULT_WEB_PORT,
    ffmpegPath: 'C:\\Tools\\ffmpeg\\bin\\ffmpeg.exe',
    ffprobePath: 'C:\\Tools\\ffmpeg\\bin\\ffprobe.exe',
    includeHidden: false,
    respectNoMedia: true,
    autoScan: true,
    scanSchedule: { mode: 'off', intervalMinutes: 60, times: [] },
    startup: { supported: true, enabled: false, needsUpdate: false },
    dataDir: 'C:\\Apps\\Mexploid\\Data',
    language: 'auto',
  };
  const listeners = new Map<string, Set<(d: unknown) => void>>();
  const emit = (ev: string, data: unknown) => listeners.get(ev)?.forEach((cb) => cb(data));
  const update = (path: string, f: (v: Video) => Video) => {
    videos = videos.map((v) => (v.path === path ? f(v) : v));
    return videos.find((v) => v.path === path) ?? null;
  };

  return {
    videos: async () => structuredClone(videos),
    video: async (p) => structuredClone(videos.find((v) => v.path === p) ?? null),
    roots: async () => [...roots],
    addRoot: async () => {
      const p = 'Y:\\追加フォルダ';
      roots = [...new Set([...roots, p])];
      return p;
    },
    removeRoot: async (p) => {
      roots = roots.filter((r) => r !== p);
      delete rootNames[p];
    },
    rootNames: async () => ({ ...rootNames }),
    setRootName: async (p, n) => {
      const t = n.trim();
      if (t) rootNames[p] = t;
      else delete rootNames[p];
    },
    rescan: async () => {
      emit('scan:state', { running: true, found: 0 });
      setTimeout(() => {
        emit('scan:state', { running: false, found: 0 });
        emit('scan:done', { added: 0, removed: 0, total: videos.length, error: '', missingRoots: null, auto: false, periodic: false });
      }, 900);
    },
    setAutoScan: async (e) => {
      settings.autoScan = e;
    },
    setScanSchedule: async (s) => {
      settings.scanSchedule = structuredClone(s);
    },
    // 登録し直し(登録済みで場所が古いとき)も、これで直る。
    setStartup: async (e) => {
      settings.startup = { supported: true, enabled: e, needsUpdate: false };
    },
    // フォルダの読み直しを模す。「星降る喫茶店」は、初回だけ新しい動画が1本見つかる。
    refreshFolder: async (dir) => {
      let added = 0;
      if (dir.endsWith('星降る喫茶店') && !videos.some((v) => v.path.includes('第99話'))) {
        videos = [
          ...videos,
          { ...videos[0], path: `${dir}\\25Q2-99_星降る喫茶店 第99話 「新しく追加された動画」.mkv`, watched: false, lastPlayedAt: '', lastPositionMs: 0, modifiedAt: new Date().toISOString(), probed: true },
        ].sort((a, b) => a.path.localeCompare(b.path));
        added = 1;
      }
      setTimeout(() => emit('folder:refreshed', { dir, added, removed: 0, error: '' }), 150);
    },
    // 起動時の自動スキャンを模す(変更なし → 通知は出ない)。
    frontendReady: async () => {
      if (!settings.autoScan) return;
      emit('scan:state', { running: true, found: 0 });
      setTimeout(() => {
        emit('scan:state', { running: false, found: 0 });
        emit('scan:done', { added: 0, removed: 0, total: videos.length, error: '', missingRoots: null, auto: true, periodic: false });
      }, 700);
    },
    scanState: async () => ({ running: false, found: 0 }),
    play: async (p) => {
      const v = update(p, (x) => ({ ...x, lastPlayedAt: new Date().toISOString() }));
      emit('playback:started', { path: p, positionMs: 0, durationMs: 0, watched: false });
      setTimeout(() => {
        const pos = 600_000;
        const nv = update(p, (x) => ({ ...x, lastPositionMs: pos }));
        emit('playback:ended', { path: p, positionMs: nv?.lastPositionMs ?? pos, durationMs: v?.durationMs ?? 0, watched: false });
      }, 1500);
    },
    setWatched: async (p, w) => {
      update(p, (x) => ({ ...x, watched: w, lastPositionMs: w ? 0 : x.lastPositionMs }));
    },
    settings: async () => ({ ...settings }),
    pickPlayer: async () => settings.playerPath,
    setWebPort: async (p) => {
      if (parsePort(p) === null) throw new Error(`ポートは ${MIN_WEB_PORT}〜${MAX_WEB_PORT} の数字で指定してください`);
      settings.webPort = p;
    },
    setLanguage: async (s) => {
      if (!['auto', 'ja', 'en'].includes(s)) throw new Error(`unknown language: ${s}`);
      settings.language = s;
    },
    pickFfmpeg: async () => settings.ffmpegPath,
    setScanOptions: async (h, n) => {
      settings.includeHidden = h;
      settings.respectNoMedia = n;
    },
    viewSettings: async () => viewJson,
    saveViewSettings: async (j) => {
      viewJson = j;
    },
    // 未取得の動画(未取得.mp4)だけ、優先取得を模して、少し遅れて長さを入れる。
    probeNow: async (paths) => {
      for (const p of paths) {
        const v = videos.find((x) => x.path === p);
        if (!v || v.probed) continue;
        setTimeout(() => {
          const nv = update(p, (x) => ({ ...x, probed: true, durationMs: 5_400_000, width: 1920, height: 1080, fps: 24 }));
          if (nv) emit('meta:updates', [nv]);
        }, 600);
      }
    },
    windowMinimise: () => {},
    windowToggleMaximise: () => {},
    windowClose: () => {},
    windowIsMaximised: async () => false,
    showSystemMenu: async () => {},
    postNcRightClick: async () => {},
    revealInExplorer: async () => {},
    copyText: async (t) => {
      await navigator.clipboard?.writeText(t).catch(() => {});
    },
    thumbUrl: (v) => {
      let h = 0;
      for (const c of v.path) h = (h * 31 + c.charCodeAt(0)) % 360;
      return svgThumb(v.path, h);
    },
    on: <T>(event: string, cb: (data: T) => void) => {
      const set = listeners.get(event) ?? new Set();
      set.add(cb as (d: unknown) => void);
      listeners.set(event, set);
      return () => set.delete(cb as (d: unknown) => void);
    },
  };
}
