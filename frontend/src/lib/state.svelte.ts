import { api } from './api';
import { continueTarget, nextSibling } from './continue';
import { baseName } from './format';
import { resolveLanguage, setLanguage, t, type LanguageSetting } from './i18n.svelte';
import { NavHistory } from './history';
import { allowScanToast, folderRefreshMessage, scanMessage } from './scanMessage';
import { addSearchHistory, clampHistoryMax, normalizeSearchHistory, removeSearchHistory } from './searchHistory';
import { nextSelection, type ClickModifiers } from './selection';
import {
  addSavedSearch,
  clampSidebarWidth,
  findSavedSearch,
  folderKey,
  moveFavorite,
  moveSavedSearch,
  removeSavedSearch,
  renameSavedSearch,
  toggleFavorite,
  togglePinned,
  toggleSection,
  type SidebarSection,
} from './sidebar';
import { Throttle } from './throttle';
import { computeListing } from './listing';
import { applyFont, applyTheme } from './theme';
import { buildTree, folderNodeOf } from './tree';
import type { FolderRefreshed, LivePlayback, MetaProgress, PlaybackEvent, ScanDone, ScanState, Settings, StatusFilter, Video } from './types';
import { cloneViewSettings, defaultViewSettings, parseViewSettings, serializeViewSettings, themeOf, type ViewSettings } from './viewSettings';
import { DEFAULT_WEB_PORT } from './webPort';

export interface Toast {
  text: string;
  kind: 'info' | 'error';
}

/** メタデータの更新は、まとめて反映する間隔(ms)。1件ごとに一覧を作り直さないため。 */
const META_FLUSH_MS = 400;
/** 表示中の動画の優先取得を、まとめて頼むまでの待ち時間(ms)。スクロール中の連続呼び出しを束ねる。 */
const META_REQUEST_MS = 150;
/** 同じフォルダを読み直す最短の間隔(ms)。ウィンドウのフォーカスが行き来しても、連続で読まない。 */
const REFRESH_MIN_MS = 3000;
/** フォルダを読めなかったときの通知を出す最短の間隔(ms)。 */
const REFRESH_ERROR_TOAST_MS = 30_000;
/** フォルダ・絞り込み・検索語(次回の起動で復元する分)を保存するまでの、まとめ待ち時間(ms)。 */
const NAV_SAVE_MS = 800;

class Library {
  // 6,000 件超の配列なので、深いリアクティブ化(プロキシ)を避けて raw にする。更新は配列ごと置き換える。
  videos = $state.raw<Video[]>([]);
  roots = $state.raw<string[]>([]);
  /** 登録フォルダに付けた名前({フルパス: 名前})。 */
  rootNames = $state.raw<Record<string, string>>({});
  view = $state<ViewSettings>(defaultViewSettings());
  settings = $state<Settings | null>(null);

  currentId = $state<string | null>(null);
  private searchValue = $state('');
  filter = $state<StatusFilter>('all');
  /** キーボード操作(↑↓・Enter)・Shift 範囲選択の基準になる行(選択中の1つとは限らない)。 */
  activePath = $state<string | null>(null);
  /** 選択中の動画のパス(複数選択)。 */
  selectedPaths = $state<Set<string>>(new Set());

  scan = $state<ScanState>({ running: false, found: 0 });
  metaProgress = $state<MetaProgress>({ running: false, done: 0, total: 0, noFfprobe: false });
  loaded = $state(false);
  toast = $state<Toast | null>(null);
  /** 今まさに再生中の動画の、軽い位置情報(無ければ null)。一覧本体には触れない。 */
  livePlayback = $state<LivePlayback | null>(null);

  tree = $derived.by(() => buildTree(this.videos, this.roots, this.rootNames));
  listing = $derived.by(() =>
    computeListing({ tree: this.tree, view: this.view, filter: this.filter, search: this.search, currentId: this.currentId }),
  );
  continueVideo = $derived.by(() => continueTarget(this.videos));
  /** 最後に再生した動画(一覧で青く強調する)。 */
  lastPlayedPath = $derived.by(() => {
    let best: Video | null = null;
    let bestT = 0;
    for (const v of this.videos) {
      const t = Date.parse(v.lastPlayedAt);
      if (!Number.isNaN(t) && t > bestT) {
        best = v;
        bestT = t;
      }
    }
    return best?.path ?? null;
  });

  /** 検索語。設定すると、次回の起動で復元できるよう覚えておく(連続する入力は、少し待ってからまとめて)。 */
  get search(): string {
    return this.searchValue;
  }
  set search(v: string) {
    this.searchValue = v;
    this.scheduleSaveNavState();
  }

  private nav = new NavHistory<string | null>(null);
  private throttle = new Throttle();
  private requestedMeta = new Set<string>();
  private navSaveTimer: ReturnType<typeof setTimeout> | undefined;
  private metaQueue: string[] = [];
  private metaReqTimer: ReturnType<typeof setTimeout> | undefined;
  private toastTimer: ReturnType<typeof setTimeout> | undefined;
  private pendingMeta = new Map<string, Video>();
  private metaTimer: ReturnType<typeof setTimeout> | undefined;
  private started = false;

  async init(): Promise<void> {
    if (this.started) return;
    this.started = true;

    api.on<ScanState>('scan:state', (s) => (this.scan = s));
    api.on<ScanDone>('scan:done', (d) => void this.onScanDone(d));
    api.on<FolderRefreshed>('folder:refreshed', (r) => void this.onFolderRefreshed(r));
    api.on<Video[]>('meta:updates', (list) => this.queueMeta(list));
    api.on<MetaProgress>('meta:progress', (p) => (this.metaProgress = p));
    api.on<PlaybackEvent>('playback:started', (e) => {
      this.livePlayback = { path: e.path, positionMs: e.positionMs, durationMs: e.durationMs };
      void this.refreshOne(e.path); // 「最後に再生した動画」の表示のため、開始時に1回だけ一覧も更新する
    });
    // 再生中は、一覧本体(videos・tree・listing)には触れない軽い状態だけを更新する。
    // 該当する行・カードが、これを見て表示を上書きするので、一覧の作り直しは起きない。
    api.on<PlaybackEvent>('playback:progress', (e) => {
      this.livePlayback = { path: e.path, positionMs: e.positionMs, durationMs: e.durationMs };
    });
    api.on<PlaybackEvent>('playback:ended', (e) => {
      if (this.livePlayback?.path === e.path) this.livePlayback = null;
      void this.refreshOne(e.path).then(() => {
        // 最後まで見終えた(=視聴済みになった)ときだけ、同じフォルダの次の動画を、視聴状態に関わらず自動で続けて再生する。
        // 位置が取れずに視聴状態が変わらなかった(noInfo)ときは、見終えた判定ではないので対象にしない。
        if (!this.view.autoPlayNext || !e.watched || e.noInfo) return;
        const next = nextSibling(this.videos, e.path);
        if (next) void this.play(next);
      });
      if (e.noInfo) {
        this.showToast(
          t('toast.noInfo', { port: this.settings?.webPort ?? DEFAULT_WEB_PORT }),
          'error',
        );
      }
    });

    try {
      this.view = parseViewSettings(await api.viewSettings());
    } catch (e) {
      this.showError(t('error.loadViewSettings'), e);
    }
    applyTheme(themeOf(this.view));
    applyFont(this.view.fontFamily);
    // 前回、開いていたフォルダ・絞り込み・検索語を復元する(存在しなくなったフォルダは、一覧側で最上位扱いになる)。
    this.currentId = this.view.lastFolderId;
    this.nav = new NavHistory<string | null>(this.currentId);
    this.filter = this.view.lastFilter;
    this.searchValue = this.view.lastSearch;
    await Promise.all([this.reload(), this.loadSettings()]);
    this.refreshCurrent();
    this.loaded = true;
    try {
      this.scan = await api.scanState();
    } catch {
      /* 状態が取れなくても致命的ではない */
    }
    // イベントの購読と最初の読み込みが済んだので、起動時の自動スキャンを始めてもらう。
    // (先に始めると、完了の通知を取りこぼして、新しい動画が一覧に出ない)
    api.frontendReady().catch((e) => this.showError(t('error.startScan'), e));
  }

  async reload(): Promise<void> {
    try {
      const [videos, roots, rootNames] = await Promise.all([api.videos(), api.roots(), api.rootNames()]);
      this.videos = videos;
      this.roots = roots;
      this.rootNames = rootNames;
    } catch (e) {
      this.showError(t('error.loadLibrary'), e);
    }
  }

  /** 登録フォルダの名前を設定して、表示に反映する。空文字なら外す。 */
  async setRootName(path: string, name: string): Promise<void> {
    try {
      await api.setRootName(path, name);
      this.rootNames = await api.rootNames();
    } catch (e) {
      this.showError(t('error.saveLibraryName'), e);
    }
  }

  async loadSettings(): Promise<void> {
    try {
      this.settings = await api.settings();
      setLanguage(resolveLanguage(this.settings.language, navigator.language));
    } catch (e) {
      this.showError(t('error.loadSettings'), e);
    }
  }

  /** 画面の言語の設定を保存して、すぐ切り替える。 */
  async setLanguageSetting(setting: LanguageSetting): Promise<void> {
    try {
      await api.setLanguage(setting);
      if (this.settings) this.settings = { ...this.settings, language: setting };
      setLanguage(resolveLanguage(setting, navigator.language));
    } catch (e) {
      this.showError(t('error.saveSettings'), e);
    }
  }

  // ---- ナビゲーション ----

  /** フォルダを開く。履歴に積む(マウスのサイドボタンや Alt+←/→ で行き来できる)。開いたフォルダは読み直す。 */
  open(id: string | null): void {
    if (id !== this.currentId) this.nav.push(id);
    this.currentId = id;
    this.clearSelection();
    this.refreshCurrent();
    this.scheduleSaveNavState();
  }

  /** 履歴を1つ戻る。戻れたら true。 */
  back(): boolean {
    const id = this.nav.back();
    if (id === undefined) return false;
    this.currentId = id;
    this.clearSelection();
    this.refreshCurrent();
    this.scheduleSaveNavState();
    return true;
  }

  /** 履歴を1つ進む。進めたら true。 */
  forward(): boolean {
    const id = this.nav.forward();
    if (id === undefined) return false;
    this.currentId = id;
    this.clearSelection();
    this.refreshCurrent();
    this.scheduleSaveNavState();
    return true;
  }

  /**
   * 開いているフォルダ・絞り込み・検索語を、次回の起動で復元できるよう覚えておく。連続する操作
   * (検索の入力、矢印キーでの絞り込み切り替えなど)をまとめるため、少し待ってから1回だけ保存する。
   * 起動直後の復元そのものでは呼ばない(this.loaded で判定)。
   */
  private scheduleSaveNavState(): void {
    if (!this.loaded) return;
    clearTimeout(this.navSaveTimer);
    this.navSaveTimer = setTimeout(() => void this.saveNavState(), NAV_SAVE_MS);
  }

  private async saveNavState(): Promise<void> {
    const next: ViewSettings = { ...this.view, lastFolderId: this.currentId, lastFilter: this.filter, lastSearch: this.search };
    this.view = next;
    try {
      await api.saveViewSettings(serializeViewSettings(next));
    } catch (e) {
      // 復元用の情報が保存できないだけで、いまの操作自体は問題ないので、通知はしない。原因追跡のためログにだけ残す。
      console.error('ナビゲーションの状態を保存できませんでした', e);
    }
  }

  // ---- 表示中のフォルダを読み直す(動画を追加・削除したら、再起動や再スキャンなしで反映する) ----

  /**
   * 表示中のフォルダを読み直す。フォルダを開いたとき、履歴を戻る/進んだとき、ウィンドウに戻ったときに呼ぶ。
   * 読み直すのはそのフォルダの直下だけなので軽い(全体のスキャンは、起動時と手動の再スキャン)。
   * 短い間に何度も呼ばれても、同じフォルダは REFRESH_MIN_MS に1回だけ。
   */
  refreshCurrent(): void {
    const dir = this.refreshTarget();
    if (dir === undefined) return;
    if (!this.throttle.allow(dir, Date.now(), REFRESH_MIN_MS)) return;
    api.refreshFolder(dir).catch((e) => this.showError(t('error.refreshFolder'), e));
  }

  /** 読み直す対象。「ファイル」表示と「すべてのフォルダ」の一覧は、特定のフォルダを開いていないので対象外。 */
  private refreshTarget(): string | undefined {
    if (this.view.display === 'files') return undefined;
    if (this.view.display === 'allFolders') return this.currentId ?? undefined;
    return this.currentId ?? ''; // 最上位は、登録フォルダのすべて(空文字)
  }

  private async onFolderRefreshed(r: FolderRefreshed): Promise<void> {
    if (r.error) {
      // NAS の未接続などで、フォルダを移動するたびにエラーが出続けないよう、通知は一定間隔に1回だけ。
      const m = folderRefreshMessage(r);
      if (m && this.throttle.allow('refresh-error', Date.now(), REFRESH_ERROR_TOAST_MS)) this.showToast(m.text, m.kind);
      return;
    }
    if (r.added === 0 && r.removed === 0) return;
    await this.reload();
    const m = folderRefreshMessage(r);
    if (m) this.showToast(m.text, m.kind);
  }

  // ---- 表示中の動画のメタデータを優先して取得する ----

  /**
   * 画面に表示されていて、長さなどが未取得の動画を、優先して取得するよう頼む。
   * バックグラウンドは全件をパス順に処理するので、待っていると、表示中の動画の番が来るまで長さが出ない。
   * 同じ動画を何度も頼まない(頼んだものは覚えておく)。スクロール中に何度も呼ばれるので、まとめて送る。
   */
  requestMeta(paths: string[]): void {
    for (const p of paths) {
      if (this.requestedMeta.has(p)) continue;
      this.requestedMeta.add(p);
      this.metaQueue.push(p);
    }
    if (this.metaQueue.length === 0 || this.metaReqTimer) return;
    this.metaReqTimer = setTimeout(() => {
      this.metaReqTimer = undefined;
      const batch = this.metaQueue.splice(0, 100);
      api.probeNow(batch).catch(() => {
        /* 優先取得は先回りの最適化。失敗しても、バックグラウンドの取得がいずれ埋める */
      });
      if (this.metaQueue.length > 0) this.requestMeta([]);
    }, META_REQUEST_MS);
  }

  goUp(): void {
    // 「すべてのフォルダ」では、開いたフォルダから一覧に戻る。階層表示では1つ上のフォルダへ。
    if (this.view.display === 'allFolders') {
      this.open(null);
      return;
    }
    const parent = this.listing.node.parent;
    this.open(parent ? parent.id : null);
  }

  setFilter(f: StatusFilter): void {
    this.filter = f;
    this.scheduleSaveNavState();
  }

  // ---- サイドバー(お気に入りフォルダ・保存した検索) ----

  /** サイドバーを開閉する(開閉状態は、次回の起動で復元する)。 */
  toggleSidebar(): void {
    this.view.sidebarOpen = !this.view.sidebarOpen;
    void this.persistView();
  }

  /** サイドバーのグループ(お気に入り・保存した検索)を開閉する。 */
  toggleSidebarSection(section: SidebarSection): void {
    this.view.sidebarCollapsed = toggleSection(this.view.sidebarCollapsed, section);
    void this.persistView();
  }

  /** ドラッグ中の幅の更新。保存は、ドラッグが終わってから commitSidebarWidth で行う。 */
  setSidebarWidth(w: number): void {
    this.view.sidebarWidth = clampSidebarWidth(w);
  }

  commitSidebarWidth(): void {
    void this.persistView();
  }

  /** フォルダをお気に入りに追加する。すでにあれば外す。 */
  toggleFavoriteFolder(id: string): void {
    this.view.favoriteFolders = toggleFavorite(this.view.favoriteFolders, id);
    void this.persistView();
  }

  /** ブックマーク(お気に入り)を、位置 gap(項目と項目の間の番号)の手前へ移して、並び順を保存する。 */
  moveFavoriteFolder(id: string, gap: number): void {
    const next = moveFavorite(this.view.favoriteFolders, id, gap);
    if (next.every((f, i) => f === this.view.favoriteFolders[i])) return;
    this.view.favoriteFolders = next;
    void this.persistView();
  }

  /** フォルダをピン留めする(一覧の先頭に固定)。すでにピン留め済みなら外す。 */
  togglePinnedFolder(id: string): void {
    this.view.pinnedFolders = togglePinned(this.view.pinnedFolders, id);
    void this.persistView();
  }

  /**
   * 動画 v が入っているフォルダへ移動する(検索結果・「ファイル」表示のような平らな一覧から、元のフォルダを
   * 見るため)。検索語は消す(残すと、移動後も検索結果の平らな一覧のままで、フォルダの中身が見えない)。
   * 「ファイル」表示にはフォルダを開く概念が無いので、階層表示に切り替える。移動後は、その動画を選択する。
   * フォルダが見つからなければ false(何もしない)。
   */
  goToFolderOf(v: Video): boolean {
    const node = folderNodeOf(this.tree, v.path);
    if (!node) return false;
    // 表示モードの変更を先に反映し(open の読み直し判定が新しいモードを見るように)、そのあとでフォルダを開く。
    if (this.view.display === 'files') void this.applyView({ ...cloneViewSettings(this.view), display: 'folders' });
    this.search = '';
    this.open(node.id);
    this.selectOnly(v.path); // open は選択を空にするので、そのあとで選ぶ
    return true;
  }

  /**
   * お気に入りのフォルダを開く。「ファイル」表示にはフォルダを開く概念が無いので、階層表示に切り替える。
   * 「すべてのフォルダ」表示は、開いたフォルダ直下の動画だけを出すので、直下に動画が無いフォルダ
   * (サブフォルダだけを持つフォルダ)のときは、空の一覧にならないよう、階層表示に切り替える。
   */
  openFavorite(id: string): void {
    const node = this.tree.byId.get(folderKey(id));
    if (!node) return;
    const d = this.view.display;
    if (d === 'files' || (d === 'allFolders' && node.videos.length === 0)) {
      // 表示モードの変更を先に反映し(open の読み直し判定が新しいモードを見るように)、最上位へ戻ってから開く。
      void this.applyView({ ...cloneViewSettings(this.view), display: 'folders' });
    }
    this.open(node.id);
  }

  /** 現在の検索語を、保存した検索に追加する。 */
  saveCurrentSearch(): void {
    const kw = this.search.trim();
    if (kw === '') return;
    if (findSavedSearch(this.view.savedSearches, kw)) {
      this.showToast(t('toast.searchAlreadySaved'));
      return;
    }
    this.view.savedSearches = addSavedSearch(this.view.savedSearches, kw);
    void this.persistView();
  }

  /**
   * 保存した検索を適用する。検索は「いま開いているフォルダの配下」だけを探すので、深い階層にいると
   * 保存した検索がヒットなしに見えてしまう。そのため、最上位のフォルダへ戻ってから検索する。
   */
  applySavedSearch(keyword: string): void {
    if (this.currentId !== null) this.open(null);
    this.search = keyword.trim();
  }

  /** 検索ボックスで Enter を押したとき、いまの検索語を履歴の先頭に残す(空なら何もしない)。 */
  recordSearch(): void {
    const next = addSearchHistory(this.view.searchHistory, this.search, this.view.searchHistoryMax);
    if (next.length === this.view.searchHistory.length && next.every((k, i) => k === this.view.searchHistory[i])) return;
    this.view.searchHistory = next;
    void this.persistView();
  }

  /** 履歴から検索語を選んだ。いま開いているフォルダのまま検索し、履歴の先頭へ移す。 */
  pickSearchHistory(keyword: string): void {
    this.search = keyword.trim();
    this.recordSearch();
  }

  removeSearchHistoryItem(keyword: string): void {
    this.view.searchHistory = removeSearchHistory(this.view.searchHistory, keyword);
    void this.persistView();
  }

  clearSearchHistory(): void {
    if (this.view.searchHistory.length === 0) return;
    this.view.searchHistory = [];
    void this.persistView();
  }

  /**
   * 検索履歴を残す件数を設定して保存する。0〜上限の整数に丸め(空・数値でなければ既定値)、減らしたときは
   * あふれた古い履歴を捨てる。画面の入力欄に戻すため、丸めた後の値を返す。
   */
  setSearchHistoryMax(n: unknown): number {
    const max = clampHistoryMax(n);
    this.view.searchHistoryMax = max;
    this.view.searchHistory = normalizeSearchHistory(this.view.searchHistory, max);
    void this.persistView();
    return max;
  }

  /** 「最後まで見たら次の動画を自動で再生」のオン・オフを保存する。 */
  setAutoPlayNext(on: boolean): void {
    this.view.autoPlayNext = on;
    void this.persistView();
  }

  /** 保存した検索(Filters)を、位置 gap(項目と項目の間の番号)の手前へ移して、並び順を保存する。 */
  moveSavedSearchBy(keyword: string, gap: number): void {
    const next = moveSavedSearch(this.view.savedSearches, keyword, gap);
    if (next.every((s, i) => s.keyword === this.view.savedSearches[i].keyword)) return;
    this.view.savedSearches = next;
    void this.persistView();
  }

  removeSavedSearchBy(keyword: string): void {
    this.view.savedSearches = removeSavedSearch(this.view.savedSearches, keyword);
    void this.persistView();
  }

  renameSavedSearchBy(keyword: string, name: string): void {
    this.view.savedSearches = renameSavedSearch(this.view.savedSearches, keyword, name);
    void this.persistView();
  }

  /** 表示設定を、そのまま保存する(サイドバーの変更など、表示モードの切り替えを伴わないとき)。 */
  private async persistView(): Promise<void> {
    try {
      await api.saveViewSettings(serializeViewSettings(this.view));
    } catch (e) {
      this.showError(t('error.saveSettings'), e);
    }
  }

  // ---- 選択(複数選択) ----

  /**
   * 一覧の行をクリックしたときの選択。Ctrl/Cmd はそのクリック分だけ選択に加える/外す(トグル)、
   * Shift は基準(activePath)から、order(いま表示中の順序)での範囲を選択する。どちらも無ければ、
   * その1件だけを選ぶ(既存の選択は捨てる)。判定そのものは selection.ts の純粋関数に任せる。
   */
  selectClick(path: string, mod: ClickModifiers, order: readonly string[]): void {
    const { selected, anchor } = nextSelection(this.selectedPaths, this.activePath, path, mod, order);
    this.selectedPaths = selected;
    this.activePath = anchor;
  }

  /** path の1件だけを選ぶ(キーボード操作・単独クリックで使う)。 */
  selectOnly(path: string): void {
    this.selectedPaths = new Set([path]);
    this.activePath = path;
  }

  /** order(いま表示中の順序)のすべてを選ぶ(Ctrl+A)。 */
  selectAll(order: readonly string[]): void {
    if (order.length === 0) return;
    this.selectedPaths = new Set(order);
    this.activePath ??= order[0];
  }

  clearSelection(): void {
    if (this.selectedPaths.size === 0 && this.activePath === null) return;
    this.selectedPaths = new Set();
    this.activePath = null;
  }

  // ---- 動画への操作 ----

  async play(v: Video): Promise<void> {
    try {
      await api.play(v.path);
    } catch (e) {
      this.showError(t('error.play'), e);
    }
  }

  async toggleWatched(v: Video): Promise<void> {
    const next = !v.watched;
    try {
      await api.setWatched(v.path, next);
      // 視聴済みにしたら、次回は最初から再生できるよう、途中の位置は表示上も消える(Go 側と同じ扱い)。
      await this.refreshOne(v.path);
    } catch (e) {
      this.showError(t('error.setWatched'), e);
    }
  }

  async reveal(v: Video): Promise<void> {
    try {
      await api.revealInExplorer(v.path);
    } catch (e) {
      this.showError(t('error.reveal'), e);
    }
  }

  async copyPath(v: Video): Promise<void> {
    try {
      await api.copyText(v.path);
      this.showToast(t('toast.copiedPath', { name: baseName(v.path) }));
    } catch (e) {
      this.showError(t('error.copy'), e);
    }
  }

  /** 選択した複数のパスを、1行ずつまとめてコピーする。 */
  async copyPaths(paths: readonly string[]): Promise<void> {
    if (paths.length === 0) return;
    try {
      await api.copyText(paths.join('\n'));
      this.showToast(t('toast.copiedPaths', { n: paths.length }));
    } catch (e) {
      this.showError(t('error.copy'), e);
    }
  }

  /** 選択した複数の動画を、まとめて視聴済み/未視聴にする。1件失敗しても、残りは続ける。 */
  async setWatchedMany(paths: readonly string[], watched: boolean): Promise<void> {
    if (paths.length === 0) return;
    const results = await Promise.allSettled(paths.map((p) => api.setWatched(p, watched)));
    const updates = new Map<string, Video>();
    await Promise.all(
      results.map(async (r, i) => {
        if (r.status !== 'fulfilled') return;
        try {
          const v = await api.video(paths[i]);
          if (v) updates.set(paths[i], v);
        } catch {
          /* 一覧の細かい更新なので、失敗しても次のイベントで追いつく */
        }
      }),
    );
    this.replaceVideos(updates);
    const failed = results.filter((r) => r.status === 'rejected').length;
    if (failed > 0) this.showToast(t('error.setWatchedMany', { n: failed }), 'error');
  }

  async rescan(): Promise<void> {
    try {
      await api.rescan();
    } catch (e) {
      // 「スキャン中です」「フォルダ未設定」は利用者向けの通知として出す。
      this.showToast(errText(e), 'error');
    }
  }

  // ---- 表示設定 ----

  async applyView(next: ViewSettings): Promise<void> {
    // 表示モードが変わったら、開いていたフォルダは意味を失うので、先頭に戻す。this.view の更新を
    // 先に行うことで、読み直し判定(refreshCurrent → refreshTarget)が新しい表示モードを見るようにする
    // (古いモードのままだと、切り替え後の最上位フォルダが読み直されないことがある)。
    const displayChanged = next.display !== this.view.display;
    this.view = cloneViewSettings(next);
    if (displayChanged) this.open(null);
    applyTheme(themeOf(this.view));
    applyFont(this.view.fontFamily);
    try {
      await api.saveViewSettings(serializeViewSettings(this.view));
    } catch (e) {
      this.showError(t('error.saveViewSettings'), e);
    }
  }

  // ---- イベント処理 ----

  private async onScanDone(d: ScanDone): Promise<void> {
    await this.reload();
    const m = scanMessage(d);
    if (m && allowScanToast(d, this.throttle, Date.now())) this.showToast(m.text, m.kind);
  }

  private async refreshOne(path: string): Promise<void> {
    try {
      const v = await api.video(path);
      if (!v) return;
      this.replaceVideos(new Map([[path, v]]));
    } catch {
      /* 一覧の細かい更新なので、失敗しても次のイベントで追いつく */
    }
  }

  private queueMeta(list: Video[]): void {
    for (const v of list) this.pendingMeta.set(v.path, v);
    if (this.metaTimer) return;
    this.metaTimer = setTimeout(() => {
      this.metaTimer = undefined;
      const batch = this.pendingMeta;
      this.pendingMeta = new Map();
      this.replaceVideos(batch);
    }, META_FLUSH_MS);
  }

  private replaceVideos(updates: Map<string, Video>): void {
    if (updates.size === 0) return;
    this.videos = this.videos.map((v) => updates.get(v.path) ?? v);
  }

  // ---- 通知 ----

  showToast(text: string, kind: Toast['kind'] = 'info'): void {
    this.toast = { text, kind };
    clearTimeout(this.toastTimer);
    this.toastTimer = setTimeout(() => (this.toast = null), kind === 'error' ? 9000 : 4500);
  }

  showError(prefix: string, e: unknown): void {
    this.showToast(`${prefix}: ${errText(e)}`, 'error');
  }

  dismissToast(): void {
    this.toast = null;
  }
}

export function errText(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === 'string') return e;
  try {
    return JSON.stringify(e);
  } catch {
    return String(e);
  }
}

export const lib = new Library();
