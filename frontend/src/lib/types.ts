// Go(db.Video)と同じ形。時刻は UTC の RFC3339 形式。
export interface Video {
  path: string;
  watched: boolean;
  lastPlayedAt: string;
  lastPositionMs: number;
  addedAt: string;
  sizeBytes: number;
  modifiedAt: string;
  durationMs: number;
  width: number;
  height: number;
  fps: number;
  probed: boolean;
}

export interface Settings {
  playerPath: string;
  /** MPC-BE の Web Interface のポート。 */
  webPort: number;
  ffmpegPath: string;
  ffprobePath: string;
  includeHidden: boolean;
  respectNoMedia: boolean;
  /** 起動時に、登録フォルダを自動でスキャンする。 */
  autoScan: boolean;
  /** 起動中の定期スキャン。 */
  scanSchedule: ScanSchedule;
  /** Windows のスタートアップへの登録の状態。 */
  startup: StartupState;
  dataDir: string;
  /** 画面の言語の設定値('auto' / 'ja' / 'en')。 */
  language: string;
}

/** Windows のスタートアップ(ログイン時の自動起動)への登録の状態。 */
export interface StartupState {
  /** この OS で登録できるか(できなければ、設定画面に出さない)。 */
  supported: boolean;
  enabled: boolean;
  /** 登録されているが、いまの exe の場所と違う(フォルダを移動したなど)。登録し直すと直る。 */
  needsUpdate: boolean;
}

/** 定期スキャンの方式。off=行わない、interval=間隔指定、times=時刻指定。 */
export type ScanScheduleMode = 'off' | 'interval' | 'times';

/** 時刻指定の1行。days は曜日(日曜=0 … 土曜=6)、time は "HH:MM"。 */
export interface ScanScheduleEntry {
  days: number[];
  time: string;
}

export interface ScanSchedule {
  mode: ScanScheduleMode;
  /** 間隔指定の間隔(分)。 */
  intervalMinutes: number;
  times: ScanScheduleEntry[];
}

export interface ScanState {
  running: boolean;
  found: number;
}

export interface ScanDone {
  added: number;
  removed: number;
  total: number;
  error: string;
  missingRoots: string[] | null;
  /** 起動時または定期の自動スキャンだった。 */
  auto: boolean;
  /** そのうち、定期スキャンだった。 */
  periodic: boolean;
}

/** フォルダを開いたとき・ウィンドウに戻ったときの、そのフォルダの読み直しの結果。 */
export interface FolderRefreshed {
  dir: string;
  added: number;
  removed: number;
  error: string;
}

export interface MetaProgress {
  running: boolean;
  done: number;
  total: number;
  noFfprobe: boolean;
}

export interface PlaybackEvent {
  path: string;
  positionMs: number;
  durationMs: number;
  watched: boolean;
  /** 長く再生されたのに再生位置が一度も取れなかった(Web Interface が使えていない)。視聴状態は更新されていない。 */
  noInfo?: boolean;
}

/** 視聴状態のフィルタ。 */
export type StatusFilter = 'all' | 'unwatched' | 'inProgress' | 'watched';

/** 再生中だけの、軽い位置情報。一覧本体(videos・tree・listing)には触れない。 */
export interface LivePlayback {
  path: string;
  positionMs: number;
  durationMs: number;
}
