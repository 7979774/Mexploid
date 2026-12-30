<script lang="ts">
  import { onMount, tick } from 'svelte';
  import AppBar from './components/AppBar.svelte';
  import Breadcrumb from './components/Breadcrumb.svelte';
  import ContextMenu, { type MenuItem } from './components/ContextMenu.svelte';
  import FileRow from './components/FileRow.svelte';
  import FilterBar from './components/FilterBar.svelte';
  import FolderRow from './components/FolderRow.svelte';
  import GridCard from './components/GridCard.svelte';
  import Icon from './components/Icon.svelte';
  import SettingsDialog from './components/SettingsDialog.svelte';
  import Sidebar from './components/Sidebar.svelte';
  import StatusText from './components/StatusText.svelte';
  import Toast from './components/Toast.svelte';
  import ViewSettingsDialog from './components/ViewSettingsDialog.svelte';
  import VirtualList from './components/VirtualList.svelte';
  import { baseName } from './lib/format';
  import { t } from './lib/i18n.svelte';
  import type { Row } from './lib/listing';
  import { isFavorite, isPinned } from './lib/sidebar';
  import { lib } from './lib/state.svelte';
  import type { FolderNode } from './lib/tree';
  import type { StatusFilter, Video } from './lib/types';

  // リスト表示: 1行の高さ。グリッド表示: カードの幅・1行(カード+余白)の高さ・カード間の余白。
  const LIST_ROW = 76;
  const CARD_W = 224; // カード本体 220px + 選択枠用に常に確保している border 2px×2
  const GRID_ROW = 212;
  const GAP = 16;

  let showView = $state(false);
  let showSettings = $state(false);
  let menu = $state<{ x: number; y: number; videos: Video[] } | null>(null);
  let folderMenu = $state<{ x: number; y: number; node: FolderNode } | null>(null);
  let sidebarRef = $state<{ hasMenu: () => boolean; closeMenu: () => void }>();
  let searchInput = $state<HTMLInputElement>();
  let contentW = $state(0);
  let listRef = $state<{ reveal: (i: number) => void }>();
  // フォルダ(+表示モード・検索語・絞り込み)ごとのスクロール位置。戻る/進む・フォルダを開き直したとき、
  // 同じ組み合わせなら元の位置に戻れるようにする(グリッド・リストの切り替えでも共有する)。
  const scrollPositions = new Map<string, number>();

  const listing = $derived(lib.listing);
  const isGrid = $derived(lib.view.layout === 'grid');
  const gridCols = $derived(Math.max(1, Math.floor((contentW - 32 + GAP) / (CARD_W + GAP))));
  const counts = $derived<Record<StatusFilter, number>>({
    all: lib.tree.top.stats.total,
    unwatched: lib.tree.top.stats.unwatched,
    inProgress: lib.tree.top.stats.inProgress,
    watched: lib.tree.top.stats.watched,
  });
  // お気に入りの追加・解除の対象になる、いま開いているフォルダ。フォルダを開いていない表示(ファイル表示・
  // 「すべてのフォルダ」の一覧)や、複数の登録フォルダを束ねる仮想の最上位(id が空)では null。
  const currentFolderId = $derived.by(() => {
    if (lib.view.display === 'files') return null;
    if (lib.view.display === 'allFolders' && !lib.currentId) return null;
    return listing.node.id || null;
  });
  const title = $derived(lib.search.trim() ? t('app.searchTitle', { keyword: lib.search.trim() }) : listing.title);
  const flatLabel = $derived(lib.search.trim() ? t('app.searchResults', { keyword: lib.search.trim(), n: listing.rows.length }) : listing.title);
  // 選択(Shift 範囲選択・全選択)の対象になる、いま表示中の動画の並び順。
  const orderedPaths = $derived(listing.rows.filter((r) => r.kind === 'file').map((r) => r.video.path));

  const rowKey = (r: Row): string => (r.kind === 'folder' ? `d:${r.node.id}` : `f:${r.video.path}`);

  onMount(() => {
    void lib.init();
    window.addEventListener('keydown', onKeydown);
    // マウスのサイドボタン(戻る=3、進む=4)。WebView2 の既定の「履歴の戻る/進む」は、このアプリには
    // 履歴が無く意味がないので止めて、フォルダを開いた履歴の移動に割り当てる。
    window.addEventListener('mousedown', onMouseButton, true);
    window.addEventListener('mouseup', onMouseButton, true);
    window.addEventListener('auxclick', onMouseButton, true);
    // 他のアプリで動画を保存して、このウィンドウに戻ってきたときに、表示中のフォルダを読み直す。
    window.addEventListener('focus', onFocus);
    document.addEventListener('visibilitychange', onFocus);
    return () => {
      window.removeEventListener('focus', onFocus);
      document.removeEventListener('visibilitychange', onFocus);
      window.removeEventListener('keydown', onKeydown);
      window.removeEventListener('mousedown', onMouseButton, true);
      window.removeEventListener('mouseup', onMouseButton, true);
      window.removeEventListener('auxclick', onMouseButton, true);
    };
  });

  function onFocus(): void {
    if (document.visibilityState === 'visible') lib.refreshCurrent();
  }

  function onMouseButton(e: MouseEvent): void {
    if (e.button !== 3 && e.button !== 4) return;
    e.preventDefault();
    e.stopPropagation();
    if (e.type !== 'mouseup') return;
    // メニューやダイアログが開いていれば、まずそれを閉じる。
    if (menu) menu = null;
    else if (folderMenu) folderMenu = null;
    else if (sidebarRef?.hasMenu()) sidebarRef.closeMenu();
    else if (showView) showView = false;
    else if (showSettings) showSettings = false;
    else if (e.button === 3) lib.back();
    else lib.forward();
  }

  // 表示されている行のうち、長さなどが未取得の動画を、優先して取得させる。
  function wantMeta(rows: readonly Row[]): void {
    const paths: string[] = [];
    for (const r of rows) if (r.kind === 'file' && !r.video.probed) paths.push(r.video.path);
    if (paths.length > 0) lib.requestMeta(paths);
  }

  function openMenu(e: MouseEvent, video: Video): void {
    // 既に複数選択されている行の上で右クリックしたときは、その選択を保ったまま(まとめて操作する)。
    // そうでなければ、右クリックした1件だけを選ぶ(既存の選択は捨てる)。
    if (!lib.selectedPaths.has(video.path) || lib.selectedPaths.size <= 1) lib.selectOnly(video.path);
    const paths = lib.selectedPaths;
    const videos = paths.size > 1 ? lib.videos.filter((v) => paths.has(v.path)) : [video];
    menu = { x: e.clientX, y: e.clientY, videos };
  }

  // 検索結果と「ファイル」表示は、フォルダをまたいだ平らな一覧。ここから、動画のフォルダへ移動できる
  // (フォルダを開いているときの一覧は、すでにそのフォルダの動画だけなので、出さない)。
  const isFlatList = $derived(lib.view.display === 'files' || lib.search.trim() !== '');

  const menuItems = $derived<MenuItem[]>(
    menu && menu.videos.length === 1
      ? [
          { id: 'play', label: t('menu.play'), icon: 'play' },
          { id: 'watched', label: t(menu.videos[0].watched ? 'menu.markUnwatched' : 'menu.markWatched'), icon: menu.videos[0].watched ? 'visibility' : 'check' },
          ...(isFlatList ? [{ id: 'goto', label: t('menu.goToFolder'), icon: 'folderOpen' } as const] : []),
          { id: 'reveal', label: t('menu.reveal'), icon: 'open' },
          { id: 'copy', label: t('menu.copyPath'), icon: 'copy' },
        ]
      : [
          { id: 'watched-on', label: t('menu.markWatchedMany', { n: menu?.videos.length ?? 0 }), icon: 'check' },
          { id: 'watched-off', label: t('menu.markUnwatchedMany', { n: menu?.videos.length ?? 0 }), icon: 'visibility' },
          { id: 'copy', label: t('menu.copyPathMany', { n: menu?.videos.length ?? 0 }), icon: 'copy' },
        ],
  );

  /** 動画のフォルダへ移動して、その動画が一覧で見える位置まで、スクロールする。 */
  async function goToFolderOf(v: Video): Promise<void> {
    if (!lib.goToFolderOf(v)) {
      lib.showToast(t('error.folderNotFound'), 'error');
      return;
    }
    // 一覧の作り直しと、フォルダごとのスクロール位置の復元(VirtualList の resetKey)が済んでから、動画の位置へ寄せる。
    await tick();
    const i = listing.rows.findIndex((r) => r.kind === 'file' && r.video.path === v.path);
    if (i >= 0) listRef?.reveal(i);
  }

  async function onMenuSelect(id: string): Promise<void> {
    const videos = menu?.videos ?? [];
    menu = null;
    if (videos.length === 1) {
      const v = videos[0];
      if (id === 'play') await lib.play(v);
      else if (id === 'watched') await lib.toggleWatched(v);
      else if (id === 'goto') await goToFolderOf(v);
      else if (id === 'reveal') await lib.reveal(v);
      else if (id === 'copy') await lib.copyPath(v);
      return;
    }
    const paths = videos.map((v) => v.path);
    if (id === 'watched-on') await lib.setWatchedMany(paths, true);
    else if (id === 'watched-off') await lib.setWatchedMany(paths, false);
    else if (id === 'copy') await lib.copyPaths(paths);
  }

  // フォルダの右クリックメニュー(お気に入り・ピン留めの追加と解除)。
  function openFolderMenu(e: MouseEvent, node: FolderNode): void {
    e.preventDefault();
    folderMenu = { x: e.clientX, y: e.clientY, node };
  }

  const folderMenuItems = $derived<MenuItem[]>(
    folderMenu
      ? [
          isFavorite(lib.view.favoriteFolders, folderMenu.node.id)
            ? { id: 'favorite', label: t('sidebar.unbookmark'), icon: 'starOutline' }
            : { id: 'favorite', label: t('menu.bookmark'), icon: 'star' },
          isPinned(lib.view.pinnedFolders, folderMenu.node.id)
            ? { id: 'pin', label: t('menu.unpin'), icon: 'pinOutline' }
            : { id: 'pin', label: t('menu.pin'), icon: 'pin' },
        ]
      : [],
  );

  function onFolderMenuSelect(id: string): void {
    const node = folderMenu?.node;
    folderMenu = null;
    if (!node) return;
    if (id === 'favorite') lib.toggleFavoriteFolder(node.id);
    else if (id === 'pin') lib.togglePinnedFolder(node.id);
  }

  // ---- キーボード ----
  function onKeydown(e: KeyboardEvent): void {
    if (showView || showSettings || menu || folderMenu || sidebarRef?.hasMenu()) return;
    // 入力欄(検索ボックス・サイドバーの名前変更)に文字を打っている間は、画面全体のショートカットを効かせない。
    const typing = document.activeElement === searchInput || document.activeElement instanceof HTMLInputElement;
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
      e.preventDefault();
      searchInput?.focus();
      searchInput?.select();
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'b') {
      e.preventDefault();
      lib.toggleSidebar();
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a' && !typing) {
      e.preventDefault();
      lib.selectAll(orderedPaths);
      return;
    }
    if (e.key === 'Escape') {
      if (lib.selectedPaths.size > 0) lib.clearSelection();
      else if (lib.search) lib.search = '';
      (document.activeElement as HTMLElement | null)?.blur?.();
      return;
    }
    if (typing) return;
    if (e.altKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) {
      e.preventDefault();
      if (e.key === 'ArrowLeft') lib.back();
      else lib.forward();
      return;
    }
    if (e.key === 'Backspace') {
      if (listing.canGoUp && !lib.search) {
        e.preventDefault();
        lib.goUp();
      }
      return;
    }
    if (isGrid) return; // 上下キーの移動はリスト表示のみ
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      moveSelection(e.key === 'ArrowDown' ? 1 : -1);
    } else if (e.key === 'Enter' && lib.activePath) {
      const v = lib.videos.find((x) => x.path === lib.activePath);
      if (v) void lib.play(v);
    }
  }

  // フレームレスウィンドウの端をつかんでのリサイズ。Wails 標準の仕組み(window.outerWidth などで
  // 端からの距離を計算する)は、ディスプレイの拡大率(125%/150%など)がある環境ではズレて、
  // 本来のウィンドウ端より内側(=一覧の表示領域)でないと反応しないことがある。CSS で正確に端に
  // 置いた専用の領域から、Wails の内部関数を直接呼ぶことで、拡大率に関係なく効くようにする。
  const resizeEdges = ['n', 's', 'w', 'e', 'nw', 'ne', 'sw', 'se'] as const;
  function onResizeMouseDown(e: MouseEvent, edge: (typeof resizeEdges)[number]): void {
    e.preventDefault();
    (window as unknown as { WailsInvoke?: (msg: string) => void }).WailsInvoke?.(`resize:${edge}-resize`);
  }

  function moveSelection(delta: number): void {
    const rows = listing.rows;
    if (rows.length === 0) return;
    const cur = rows.findIndex((r) => r.kind === 'file' && r.video.path === lib.activePath);
    let i = cur < 0 ? (delta > 0 ? -1 : rows.length) : cur;
    for (;;) {
      i += delta;
      if (i < 0 || i >= rows.length) return;
      const r = rows[i];
      if (r.kind === 'file') {
        lib.selectOnly(r.video.path);
        listRef?.reveal(i);
        return;
      }
    }
  }
</script>

<div class="app">
  <AppBar
    title={title}
    canGoUp={listing.canGoUp && !lib.search.trim()}
    sidebarOpen={lib.view.sidebarOpen}
    onsidebar={() => lib.toggleSidebar()}
    onback={() => lib.goUp()}
    onview={() => (showView = true)}
    onsettings={() => (showSettings = true)}
  />
  <div class="body">
  {#if lib.view.sidebarOpen}
    <Sidebar
      bind:this={sidebarRef}
      tree={lib.tree}
      favorites={lib.view.favoriteFolders}
      savedSearches={lib.view.savedSearches}
      search={lib.search}
      {currentFolderId}
      width={lib.view.sidebarWidth}
      collapsed={lib.view.sidebarCollapsed}
      ontogglesection={(s) => lib.toggleSidebarSection(s)}
      onopenfavorite={(id) => lib.openFavorite(id)}
      ontogglefavorite={(id) => lib.toggleFavoriteFolder(id)}
      onreorderfavorite={(id, gap) => lib.moveFavoriteFolder(id, gap)}
      onapplysearch={(k) => lib.applySavedSearch(k)}
      onsavesearch={() => lib.saveCurrentSearch()}
      onremovesearch={(k) => lib.removeSavedSearchBy(k)}
      onrenamesearch={(k, n) => lib.renameSavedSearchBy(k, n)}
      onreordersearch={(k, gap) => lib.moveSavedSearchBy(k, gap)}
      onresize={(w) => lib.setSidebarWidth(w)}
      onresizeend={() => lib.commitSidebarWidth()}
    />
  {/if}
  <div class="content">
  <FilterBar
    filter={lib.filter}
    {counts}
    bind:search={lib.search}
    bind:searchInput
    history={lib.view.searchHistory}
    onfilter={(f) => lib.setFilter(f)}
    onsubmit={() => lib.recordSearch()}
    onpick={(k) => lib.pickSearchHistory(k)}
    onremove={(k) => lib.removeSearchHistoryItem(k)}
    onclear={() => lib.clearSearchHistory()}
  />

  <main bind:clientWidth={contentW}>
    {#if !lib.loaded}
      <p class="empty">{t('app.loading')}</p>
    {:else if lib.videos.length === 0}
      <div class="onboarding">
        <Icon name="folder" size={72} />
        <h2>{t('app.onboardingTitle')}</h2>
        <p>{t('app.onboardingText')}</p>
        <button class="cta" onclick={() => (showSettings = true)}>{t('app.openSettings')}</button>
      </div>
    {:else if listing.rows.length === 0}
      <p class="empty">
        {lib.search.trim() ? t('app.noMatch', { keyword: lib.search.trim() }) : t('app.noVideos')}
      </p>
    {:else if isGrid}
      <!-- グリッドも、リストと同じ1段階の {#each}(VirtualList 内部)で、1件ずつ描く(理由は VirtualList.svelte)。 -->
      <VirtualList
        bind:this={listRef}
        items={listing.rows}
        rowHeight={GRID_ROW}
        itemKey={rowKey}
        columns={gridCols}
        colWidth={CARD_W}
        gap={GAP}
        padLeft={16}
        resetKey={`${lib.currentId}|${lib.view.display}|${lib.search}|${lib.filter}`}
        positions={scrollPositions}
        onvisible={wantMeta}
      >
        {#snippet row(item: Row)}
          <GridCard
            {item}
            view={lib.view}
            selectedPaths={lib.selectedPaths}
            live={lib.livePlayback}
            last={item.kind === 'file' && lib.lastPlayedPath === item.video.path}
            onselect={(e) => item.kind === 'file' && lib.selectClick(item.video.path, { toggle: e.ctrlKey || e.metaKey, range: e.shiftKey }, orderedPaths)}
            onplay={() => item.kind === 'file' && lib.play(item.video)}
            onopen={() => item.kind === 'folder' && lib.open(item.node.id)}
            onmenu={(e) => (item.kind === 'file' ? openMenu(e, item.video) : openFolderMenu(e, item.node))}
          />
        {/snippet}
      </VirtualList>
    {:else}
      <VirtualList
        bind:this={listRef}
        items={listing.rows}
        rowHeight={LIST_ROW}
        itemKey={rowKey}
        resetKey={`${lib.currentId}|${lib.view.display}|${lib.search}|${lib.filter}`}
        positions={scrollPositions}
        onvisible={wantMeta}
      >
        {#snippet row(item: Row)}
          {#if item.kind === 'folder'}
            <FolderRow node={item.node} subtitle={item.subtitle} pinned={item.pinned} path={lib.view.display === 'allFolders'} onopen={() => lib.open(item.node.id)} onmenu={(e) => openFolderMenu(e, item.node)} />
          {:else}
            <FileRow
              video={item.video}
              view={lib.view}
              selectedPaths={lib.selectedPaths}
              live={lib.livePlayback}
              last={lib.lastPlayedPath === item.video.path}
              onselect={(e) => lib.selectClick(item.video.path, { toggle: e.ctrlKey || e.metaKey, range: e.shiftKey }, orderedPaths)}
              onplay={() => lib.play(item.video)}
              onmenu={(e) => openMenu(e, item.video)}
            />
          {/if}
        {/snippet}
      </VirtualList>
    {/if}

    {#if lib.continueVideo}
      <button class="fab" title={t('app.continueHint', { name: baseName(lib.continueVideo.path) })} aria-label={t('app.continue')} onclick={() => lib.continueVideo && lib.play(lib.continueVideo)}>
        <Icon name="play" size={28} />
      </button>
    {/if}
  </main>

  <Breadcrumb crumbs={listing.crumbs} label={flatLabel} onnavigate={(id) => lib.open(id)}>
    <StatusText scan={lib.scan} meta={lib.metaProgress} />
    <button class="rescan" class:spin={lib.scan.running} title={t('app.rescan')} aria-label={t('app.rescan')} onclick={() => lib.rescan()} disabled={lib.scan.running}>
      <Icon name="refresh" size={16} />
    </button>
  </Breadcrumb>
  </div>
  </div>
</div>

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} items={menuItems} onselect={onMenuSelect} onclose={() => (menu = null)} />
{/if}
{#if folderMenu}
  <ContextMenu x={folderMenu.x} y={folderMenu.y} items={folderMenuItems} onselect={onFolderMenuSelect} onclose={() => (folderMenu = null)} />
{/if}
{#if showView}<ViewSettingsDialog onclose={() => (showView = false)} />{/if}
{#if showSettings}<SettingsDialog onclose={() => (showSettings = false)} />{/if}
{#if lib.toast}<Toast toast={lib.toast} ondismiss={() => lib.dismissToast()} />{/if}

<!-- ウィンドウ端をつかんでのリサイズ用(見た目は無し)。ダイアログより手前に置くが、ごく細い帯なので邪魔にならない。 -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="resize-edges" aria-hidden="true">
  <div class="edge n" onmousedown={(e) => onResizeMouseDown(e, 'n')}></div>
  <div class="edge s" onmousedown={(e) => onResizeMouseDown(e, 's')}></div>
  <div class="edge w" onmousedown={(e) => onResizeMouseDown(e, 'w')}></div>
  <div class="edge e" onmousedown={(e) => onResizeMouseDown(e, 'e')}></div>
  <div class="corner nw" onmousedown={(e) => onResizeMouseDown(e, 'nw')}></div>
  <div class="corner ne" onmousedown={(e) => onResizeMouseDown(e, 'ne')}></div>
  <div class="corner sw" onmousedown={(e) => onResizeMouseDown(e, 'sw')}></div>
  <div class="corner se" onmousedown={(e) => onResizeMouseDown(e, 'se')}></div>
</div>

<style>
  .app { display: grid; grid-template-rows: auto minmax(0, 1fr); height: 100vh; }
  /* タイトルバーの下は、「サイドバー | 本体(フィルタバー・一覧・パンくず)」の横並び。 */
  .body { display: flex; min-height: 0; }
  .content { flex: 1; min-width: 0; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; }
  main { position: relative; min-height: 0; }
  .empty { margin: 80px 0; text-align: center; color: var(--text-dim); }
  .onboarding { display: flex; flex-direction: column; align-items: center; gap: 12px; margin-top: 12vh; text-align: center; color: var(--text-dim); }
  .onboarding h2 { margin: 8px 0 0; color: var(--text); font-weight: 500; }
  .onboarding p { margin: 0; max-width: 420px; line-height: 1.7; }
  .onboarding :global(svg) { color: color-mix(in srgb, var(--text) 22%, var(--bg)); }
  .cta { margin-top: 12px; height: 42px; padding: 0 24px; border-radius: 21px; background: var(--accent); color: var(--on-accent); font-weight: 600; }
  .cta:hover { background: var(--accent-hover); }
  .fab {
    position: absolute;
    right: 20px;
    bottom: 16px;
    width: 48px;
    height: 48px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--accent);
    color: var(--on-accent);
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.5);
  }
  .fab:hover { background: var(--accent-hover); }
  /* 再スキャン: 下のパンくずバー(ステータス表示の左)に置く、小さなアイコンボタン。 */
  .rescan {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    flex: none;
    color: color-mix(in srgb, var(--on-bar) 78%, var(--bar-dim));
  }
  .rescan:hover:not(:disabled) { color: var(--on-bar); }
  .rescan:disabled { opacity: 0.8; cursor: default; }
  .rescan.spin :global(svg) { animation: spin 0.9s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }

  /* リサイズ用の帯。position: fixed なので、常にビューポート(=ウィンドウ)の本当の端に来る
     (Wails 標準の判定が window.outerWidth 基準でズレる、拡大率のある環境でも影響を受けない)。
     ラッパーは pointer-events: none にして、細い帯の部分だけをクリック可能にする。 */
  .resize-edges { position: fixed; inset: 0; pointer-events: none; z-index: 2000000000; }
  .resize-edges .edge, .resize-edges .corner { position: fixed; pointer-events: auto; }
  .edge.n, .edge.s { left: 8px; right: 8px; height: 4px; }
  .edge.w, .edge.e { top: 8px; bottom: 8px; width: 4px; }
  .edge.n { top: 0; cursor: n-resize; }
  .edge.s { bottom: 0; cursor: s-resize; }
  .edge.w { left: 0; cursor: w-resize; }
  .edge.e { right: 0; cursor: e-resize; }
  .corner { width: 8px; height: 8px; }
  .corner.nw { top: 0; left: 0; cursor: nw-resize; }
  .corner.ne { top: 0; right: 0; cursor: ne-resize; }
  .corner.sw { bottom: 0; left: 0; cursor: sw-resize; }
  .corner.se { bottom: 0; right: 0; cursor: se-resize; }
</style>
