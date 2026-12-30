import * as Go from '../../wailsjs/go/main/App';
import { main } from '../../wailsjs/go/models';
import { EventsOn, Quit, WindowIsMaximised, WindowMinimise, WindowToggleMaximise } from '../../wailsjs/runtime/runtime';
import { createMockApi } from './mock';
import { scheduleFromBackend } from './scanSchedule';
import type { ScanSchedule, Settings, ScanState, Video } from './types';

/** フロントから見たバックエンド。Wails 内では Go を、ブラウザ単体(開発時)ではモックを使う。 */
export interface Api {
  videos(): Promise<Video[]>;
  video(path: string): Promise<Video | null>;
  roots(): Promise<string[]>;
  addRoot(): Promise<string>;
  removeRoot(path: string): Promise<void>;
  /** 登録フォルダに付けた名前({フルパス: 名前})。付けていないフォルダは含まれない。 */
  rootNames(): Promise<Record<string, string>>;
  /** 登録フォルダの名前を設定する。空文字なら外して、フォルダ名の表示に戻す。 */
  setRootName(path: string, name: string): Promise<void>;
  rescan(): Promise<void>;
  scanState(): Promise<ScanState>;
  play(path: string): Promise<void>;
  setWatched(path: string, watched: boolean): Promise<void>;
  settings(): Promise<Settings>;
  pickPlayer(): Promise<string>;
  /** MPC-BE の Web Interface のポートを保存し、すぐ反映する。範囲外ならエラー。 */
  setWebPort(port: number): Promise<void>;
  /** 画面の言語の設定('auto' / 'ja' / 'en')を保存する。トレイのメニューなど Go 側の文言にもすぐ反映される。 */
  setLanguage(setting: string): Promise<void>;
  pickFfmpeg(): Promise<string>;
  setScanOptions(includeHidden: boolean, respectNoMedia: boolean): Promise<void>;
  setAutoScan(enabled: boolean): Promise<void>;
  /** 定期スキャンの設定。保存してすぐ反映する。 */
  setScanSchedule(schedule: ScanSchedule): Promise<void>;
  /** Windows のスタートアップへの登録・解除。登録は、いまの exe の場所で行う(登録し直しにも使う)。 */
  setStartup(enabled: boolean): Promise<void>;
  /**
   * フォルダを読み直して、増減を反映する(結果は "folder:refreshed" イベント)。空文字なら、登録フォルダすべて。
   * フォルダを開いたときと、ウィンドウに戻ったときに呼ぶ。
   */
  refreshFolder(dir: string): Promise<void>;
  /** 画面がイベントの購読と最初の読み込みを終えたことを知らせる。起動時の自動スキャンは、これを合図に始まる。 */
  frontendReady(): Promise<void>;
  viewSettings(): Promise<string>;
  saveViewSettings(json: string): Promise<void>;
  revealInExplorer(path: string): Promise<void>;
  copyText(text: string): Promise<void>;
  /** 表示中の動画のメタデータ(長さ・解像度)を、バックグラウンドの順番を待たずに優先して取得させる。 */
  probeNow(paths: string[]): Promise<void>;
  /** タイトルバー(画面側で描画)のウィンドウ操作。 */
  windowMinimise(): void;
  windowToggleMaximise(): void;
  windowClose(): void;
  windowIsMaximised(): Promise<boolean>;
  /**
   * マウスカーソルの位置に、ウィンドウの標準のシステムメニュー(元に戻す・移動・最小化・最大化・閉じる)を出す。
   * フレームレスのウィンドウでは、タイトルバーの右クリックを OS が処理しないので、画面側から呼ぶ。
   * メニューが閉じるまで解決しない。
   */
  showSystemMenu(): Promise<void>;
  postNcRightClick(hit: number): Promise<void>;
  /** サムネイルの URL。Go 側の AssetServer が、表示されたときに生成して返す。 */
  thumbUrl(v: Video): string;
  /** バックエンドからのイベントを購読する。戻り値は購読解除。 */
  on<T>(event: string, cb: (data: T) => void): () => void;
}

const realApi: Api = {
  videos: () => Go.Videos(),
  video: async (path) => (await Go.Video(path)) ?? null,
  roots: () => Go.Roots(),
  addRoot: () => Go.AddRoot(),
  removeRoot: (p) => Go.RemoveRoot(p),
  rootNames: async () => (await Go.RootNames()) ?? {},
  setRootName: (p, n) => Go.SetRootName(p, n),
  rescan: () => Go.Rescan(),
  scanState: () => Go.ScanState(),
  play: (p) => Go.Play(p),
  setWatched: (p, w) => Go.SetWatched(p, w),
  settings: async () => {
    const g = await Go.Settings();
    return { ...g, scanSchedule: scheduleFromBackend(g.scanSchedule) };
  },
  pickPlayer: () => Go.PickPlayer(),
  setWebPort: (p) => Go.SetWebPort(p),
  setLanguage: (s) => Go.SetLanguage(s),
  pickFfmpeg: () => Go.PickFfmpeg(),
  setScanOptions: (h, n) => Go.SetScanOptions(h, n),
  setAutoScan: (e) => Go.SetAutoScan(e),
  setScanSchedule: (s) => Go.SetScanSchedule(main.ScanSchedule.createFrom(s)),
  setStartup: (e) => Go.SetStartup(e),
  refreshFolder: (d) => Go.RefreshFolder(d),
  frontendReady: () => Go.FrontendReady(),
  viewSettings: () => Go.ViewSettings(),
  saveViewSettings: (j) => Go.SaveViewSettings(j),
  revealInExplorer: (p) => Go.RevealInExplorer(p),
  copyText: (t) => Go.CopyText(t),
  probeNow: (paths) => Go.ProbeNow(paths),
  windowMinimise: () => WindowMinimise(),
  windowToggleMaximise: () => WindowToggleMaximise(),
  windowClose: () => Quit(),
  windowIsMaximised: () => WindowIsMaximised(),
  showSystemMenu: () => Go.ShowSystemMenu(),
  postNcRightClick: (hit) => Go.PostNcRightClick(hit),
  thumbUrl: (v) => `/thumb?p=${encodeURIComponent(v.path)}&v=${Date.parse(v.modifiedAt) || 0}`,
  on: <T>(event: string, cb: (data: T) => void) => EventsOn(event, cb),
};

/** Wails の中では window.go が注入される。無ければ(ブラウザで開発サーバーを見ているとき)モックにする。 */
const inWails = typeof window !== 'undefined' && 'go' in window;

export const api: Api = inWails ? realApi : createMockApi();
