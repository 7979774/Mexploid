<script lang="ts">
  import { isNoopGap, verticalGapIndex } from '../lib/reorder';
  import {
    findSavedSearch,
    folderKey,
    keywordKey,
    SIDEBAR_DEFAULT_WIDTH,
    type SavedSearch,
    type SidebarSection,
  } from '../lib/sidebar';
  import { t } from '../lib/i18n.svelte';
  import { homeLabel, type FolderNode, type Tree } from '../lib/tree';
  import ContextMenu, { type MenuItem } from './ContextMenu.svelte';
  import Icon from './Icon.svelte';

  let {
    tree,
    favorites,
    savedSearches,
    search,
    currentFolderId,
    width,
    collapsed,
    ontogglesection,
    onopenfavorite,
    ontogglefavorite,
    onreorderfavorite,
    onapplysearch,
    onsavesearch,
    onremovesearch,
    onrenamesearch,
    onreordersearch,
    onresize,
    onresizeend,
  }: {
    tree: Tree;
    favorites: readonly string[];
    savedSearches: readonly SavedSearch[];
    /** 検索ボックスの現在の語(適用中の保存検索の強調と、「保存」ボタンの可否に使う)。 */
    search: string;
    /** いま開いているフォルダ(フルパス)。フォルダを開いていない表示(ファイル表示・一覧)では null。 */
    currentFolderId: string | null;
    width: number;
    /** 閉じているグループ。 */
    collapsed: readonly SidebarSection[];
    ontogglesection: (section: SidebarSection) => void;
    onopenfavorite: (id: string) => void;
    ontogglefavorite: (id: string) => void;
    /** ブックマークを、位置 gap(項目と項目の間の番号。0 が先頭の手前)の手前へ移す。 */
    onreorderfavorite: (id: string, gap: number) => void;
    onapplysearch: (keyword: string) => void;
    onsavesearch: () => void;
    onremovesearch: (keyword: string) => void;
    onrenamesearch: (keyword: string, name: string) => void;
    /** 保存した検索を、位置 gap(項目と項目の間の番号。0 が先頭の手前)の手前へ移す。 */
    onreordersearch: (keyword: string, gap: number) => void;
    onresize: (width: number) => void;
    onresizeend: () => void;
  } = $props();

  type FavItem = { id: string; key: string; name: string; node: FolderNode | undefined };

  const lastSegment = (id: string): string => id.split(/[\\/]/).filter((s) => s !== '').pop() ?? id;

  const favItems = $derived<FavItem[]>(
    favorites.map((id) => {
      const key = folderKey(id);
      const node = tree.byId.get(key);
      return { id, key, node, name: node ? node.label || homeLabel() : lastSegment(id) };
    }),
  );
  const favoritesOpen = $derived(!collapsed.includes('favorites'));
  const searchesOpen = $derived(!collapsed.includes('searches'));
  const currentKey = $derived(currentFolderId ? folderKey(currentFolderId) : null);
  const currentIsFavorite = $derived(currentKey !== null && favItems.some((f) => f.key === currentKey));
  const searchKey = $derived(keywordKey(search));
  const canSaveSearch = $derived(searchKey !== '' && !findSavedSearch(savedSearches, search));

  // ---- 右クリックメニュー・名前の変更 ----
  let menu = $state<{ x: number; y: number; kind: 'fav' | 'search'; key: string } | null>(null);
  let renaming = $state<{ keyword: string; value: string } | null>(null);

  /** 親(App)が、サイドバーのメニューが開いているかを調べ、マウスのサイドボタン・Esc で閉じるために使う。 */
  export function hasMenu(): boolean {
    return menu !== null;
  }
  export function closeMenu(): void {
    menu = null;
  }

  const menuItems = $derived<MenuItem[]>(
    menu?.kind === 'search'
      ? [
          { id: 'rename', label: t('sidebar.rename'), icon: 'edit' },
          { id: 'delete', label: t('sidebar.delete'), icon: 'delete' },
        ]
      : [{ id: 'remove', label: t('sidebar.unbookmark'), icon: 'starOutline' }],
  );

  function onMenuSelect(id: string): void {
    const m = menu;
    menu = null;
    if (!m) return;
    if (id === 'remove') ontogglefavorite(m.key);
    else if (id === 'delete') onremovesearch(m.key);
    else if (id === 'rename') {
      const s = findSavedSearch(savedSearches, m.key);
      if (s) renaming = { keyword: s.keyword, value: s.name };
    }
  }

  function openMenu(e: MouseEvent, kind: 'fav' | 'search', key: string): void {
    e.preventDefault();
    menu = { x: e.clientX, y: e.clientY, kind, key };
  }

  function commitRename(): void {
    const r = renaming;
    if (!r) return;
    renaming = null;
    onrenamesearch(r.keyword, r.value);
  }

  function onRenameKey(e: KeyboardEvent): void {
    // 入力中のキーは、画面全体のショートカット(Backspace で上へ、Esc で検索を消す、など)に渡さない。
    e.stopPropagation();
    if (e.key === 'Enter') commitRename();
    else if (e.key === 'Escape') renaming = null;
  }

  function focusSelect(node: HTMLInputElement): void {
    node.focus();
    node.select();
  }

  // ---- ブックマーク・フィルターのドラッグ並べ替え ----
  // 2つの一覧(fav=ブックマーク、search=フィルター)で、同じ処理を使う。ドラッグは同時に1つだけ。
  type ListKind = 'fav' | 'search';
  // マウスを押して、この距離(px)以上動かしたら、クリックではなくドラッグとみなす。
  const DRAG_START_PX = 4;
  /** 押している最中(まだドラッグかどうか分からない)。 */
  let pressed: { kind: ListKind; key: string; from: number; x: number; y: number; pointerId: number; el: HTMLElement } | null = null;
  /** ドラッグ中。gap は、いまの位置で離したときの挿入位置(項目と項目の間の番号)。 */
  let drag = $state<{ kind: ListKind; key: string; from: number; gap: number } | null>(null);
  let favList = $state<HTMLElement>();
  let searchList = $state<HTMLElement>();
  /** ドラッグを終えた直後のクリックでは、項目を開かない・適用しない。 */
  let suppressClick = false;

  /** 縦の位置 y に対応する挿入位置。各項目の縦の中央より下にあれば、その項目の後ろ。 */
  function gapAt(kind: ListKind, y: number): number {
    const items = (kind === 'fav' ? favList : searchList)?.querySelectorAll<HTMLElement>('[data-drag-item]') ?? [];
    return verticalGapIndex([...items].map((el) => el.getBoundingClientRect()), y);
  }

  /** この一覧の i 番目の手前に、離したときの挿入位置の線を出すか(位置が変わらない場所には出さない)。 */
  function showDropBefore(kind: ListKind, i: number): boolean {
    return drag !== null && drag.kind === kind && drag.gap === i && !isNoopGap(drag.from, i);
  }
  /** 末尾(n 件目)の後ろに線を出すか。 */
  function showDropAfter(kind: ListKind, i: number, n: number): boolean {
    return drag !== null && drag.kind === kind && i === n - 1 && drag.gap === n && !isNoopGap(drag.from, n);
  }
  const isDragging = (kind: ListKind, key: string): boolean => drag !== null && drag.kind === kind && drag.key === key;

  function onDragDown(e: PointerEvent, kind: ListKind, key: string, from: number): void {
    if (e.button !== 0) return;
    pressed = { kind, key, from, x: e.clientX, y: e.clientY, pointerId: e.pointerId, el: e.currentTarget as HTMLElement };
  }

  function onDragMove(e: PointerEvent): void {
    if (!pressed) return;
    if (!drag) {
      if (Math.hypot(e.clientX - pressed.x, e.clientY - pressed.y) < DRAG_START_PX) return;
      drag = { kind: pressed.kind, key: pressed.key, from: pressed.from, gap: pressed.from };
      try {
        // ポインタを項目に固定して、一覧の外に出ても、動きと離したときを受け取る。
        pressed.el.setPointerCapture(pressed.pointerId);
      } catch {
        /* すでに離されたなど。固定できなくても、一覧の上での操作は続けられる */
      }
    }
    drag.gap = gapAt(drag.kind, e.clientY);
  }

  function endDrag(commit: boolean): void {
    const d = drag;
    pressed = null;
    drag = null;
    if (!d) return;
    suppressClick = true;
    setTimeout(() => (suppressClick = false), 0);
    if (!commit || d.gap === d.from || d.gap === d.from + 1) return; // 位置が変わらないときは、何もしない
    if (d.kind === 'fav') onreorderfavorite(d.key, d.gap);
    else onreordersearch(d.key, d.gap);
  }

  function onDragUp(): void {
    endDrag(true);
  }

  /** ドラッグ中の Esc は、並べ替えの取り消しだけにする(画面全体の Esc の動きには渡さない)。 */
  function onWindowKeydownCapture(e: KeyboardEvent): void {
    if (drag && e.key === 'Escape') {
      e.stopPropagation();
      e.preventDefault();
      endDrag(false);
    }
  }

  // ---- 幅のドラッグ ----
  let aside = $state<HTMLElement>();
  let dragging = false;

  function onGripDown(e: PointerEvent): void {
    e.preventDefault();
    dragging = true;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }
  function onGripMove(e: PointerEvent): void {
    if (dragging && aside) onresize(e.clientX - aside.getBoundingClientRect().left);
  }
  function onGripUp(): void {
    if (!dragging) return;
    dragging = false;
    onresizeend();
  }
  function onGripDblClick(): void {
    onresize(SIDEBAR_DEFAULT_WIDTH);
    onresizeend();
  }
</script>

<svelte:window onkeydowncapture={onWindowKeydownCapture} />

<aside bind:this={aside} style:width="{width}px" aria-label={t('sidebar.label')}>
  <div class="scroll">
    <section>
      <header>
        <button class="toggle" aria-expanded={favoritesOpen} onclick={() => ontogglesection('favorites')}>
          <span class="chev" class:open={favoritesOpen}><Icon name="chevron" size={16} /></span>
          <h2>Bookmarks</h2>
        </button>
        <button
          class="act"
          disabled={currentFolderId === null}
          title={currentFolderId === null
            ? t('sidebar.bookmarkNeedsFolder')
            : currentIsFavorite
              ? t('sidebar.unbookmarkCurrent')
              : t('sidebar.bookmarkCurrent')}
          aria-label={t('sidebar.toggleBookmark')}
          onclick={() => currentFolderId !== null && ontogglefavorite(currentFolderId)}
        >
          <Icon name={currentIsFavorite ? 'star' : 'starOutline'} size={16} />
        </button>
      </header>
      {#if favoritesOpen}
      <ul bind:this={favList} class:reordering={drag?.kind === 'fav'}>
        {#each favItems as f, i (f.key)}
          <li
            data-drag-item
            class:dragging={isDragging('fav', f.key)}
            class:dropBefore={showDropBefore('fav', i)}
            class:dropAfter={showDropAfter('fav', i, favItems.length)}
          >
            <button
              class="item"
              class:on={currentKey === f.key}
              class:missing={!f.node}
              title={t(f.node ? 'sidebar.bookmarkHint' : 'sidebar.bookmarkMissingHint', { path: f.id })}
              onclick={() => !suppressClick && f.node && onopenfavorite(f.id)}
              oncontextmenu={(e) => openMenu(e, 'fav', f.id)}
              onpointerdown={(e) => onDragDown(e, 'fav', f.key, i)}
              onpointermove={onDragMove}
              onpointerup={onDragUp}
              onpointercancel={() => endDrag(false)}
            >
              <span class="ico"><Icon name="star" size={16} /></span>
              <span class="label">{f.name}</span>
              {#if f.node && f.node.stats.unwatched > 0}<span class="badge" title={t('folder.unwatchedHint')}>{f.node.stats.unwatched}</span>{/if}
            </button>
          </li>
        {/each}
      </ul>
      {/if}
    </section>

    <section>
      <header>
        <button class="toggle" aria-expanded={searchesOpen} onclick={() => ontogglesection('searches')}>
          <span class="chev" class:open={searchesOpen}><Icon name="chevron" size={16} /></span>
          <h2>Filters</h2>
        </button>
        <button
          class="act"
          disabled={!canSaveSearch}
          title={t(searchKey === '' ? 'sidebar.saveSearchNeedsText' : canSaveSearch ? 'sidebar.saveSearch' : 'toast.searchAlreadySaved')}
          aria-label={t('sidebar.saveSearch')}
          onclick={onsavesearch}
        >
          <Icon name="add" size={16} />
        </button>
      </header>
      {#if searchesOpen}
      <ul bind:this={searchList} class:reordering={drag?.kind === 'search'}>
        {#each savedSearches as s, i (keywordKey(s.keyword))}
          <li
            data-drag-item
            class:dragging={isDragging('search', keywordKey(s.keyword))}
            class:dropBefore={showDropBefore('search', i)}
            class:dropAfter={showDropAfter('search', i, savedSearches.length)}
          >
            {#if renaming && keywordKey(renaming.keyword) === keywordKey(s.keyword)}
              <input
                class="rename"
                type="text"
                aria-label={t('sidebar.searchName')}
                bind:value={renaming.value}
                use:focusSelect
                onkeydown={onRenameKey}
                onblur={commitRename}
              />
            {:else}
              <button
                class="item"
                class:on={searchKey === keywordKey(s.keyword)}
                title={s.name === s.keyword ? t('sidebar.searchHint', { name: s.keyword }) : t('sidebar.namedSearchHint', { name: s.name, keyword: s.keyword })}
                onclick={() => !suppressClick && onapplysearch(s.keyword)}
                oncontextmenu={(e) => openMenu(e, 'search', s.keyword)}
                onpointerdown={(e) => onDragDown(e, 'search', keywordKey(s.keyword), i)}
                onpointermove={onDragMove}
                onpointerup={onDragUp}
                onpointercancel={() => endDrag(false)}
              >
                <span class="ico"><Icon name="search" size={16} /></span>
                <span class="label">{s.name}</span>
              </button>
            {/if}
          </li>
        {/each}
      </ul>
      {/if}
    </section>
  </div>

  <!-- 幅を変える帯(ダブルクリックで既定の幅に戻る)。 -->
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div
    class="grip"
    role="separator"
    aria-orientation="vertical"
    aria-label={t('sidebar.width')}
    title={t('sidebar.widthHint')}
    onpointerdown={onGripDown}
    onpointermove={onGripMove}
    onpointerup={onGripUp}
    onpointercancel={onGripUp}
    ondblclick={onGripDblClick}
  ></div>
</aside>

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} items={menuItems} onselect={onMenuSelect} onclose={() => (menu = null)} />
{/if}

<style>
  aside {
    position: relative;
    flex: none;
    min-width: 0;
    /* 狭いウィンドウでも、一覧の側に最低限の幅を残す。 */
    max-width: calc(100vw - 420px);
    background: var(--surface);
    border-right: 1px solid var(--border);
  }
  .scroll { height: 100%; overflow-y: auto; overflow-x: hidden; padding: 8px 0 12px; }
  section + section { margin-top: 12px; }
  header { display: flex; align-items: center; gap: 4px; padding: 0 8px 0 6px; height: 28px; }
  /* 見出し全体が、グループを開閉するボタン。 */
  .toggle { flex: 1; min-width: 0; display: flex; align-items: center; gap: 2px; height: 100%; padding: 0 4px; border-radius: 6px; text-align: left; color: var(--text-dim); }
  .toggle:hover { background: var(--surface-2); color: var(--text); }
  .chev { display: flex; transition: transform 0.12s; }
  .chev.open { transform: rotate(90deg); }
  h2 { margin: 0; font-size: 12px; font-weight: 600; letter-spacing: 0.04em; }
  .act { width: 24px; height: 24px; border-radius: 50%; display: grid; place-items: center; color: var(--text-dim); }
  .act:hover:not(:disabled) { color: var(--accent-fg); }
  .act:disabled { opacity: 0.4; cursor: default; }
  ul { list-style: none; margin: 0; padding: 0 6px; }

  /* 並べ替え中: 動かしている項目を薄くし、離したときに入る位置に線を出す。ドラッグ中は文字を選択させない。 */
  ul.reordering { user-select: none; cursor: grabbing; }
  ul.reordering .item { cursor: grabbing; }
  li { position: relative; }
  li.dragging { opacity: 0.45; }
  li.dropBefore::before,
  li.dropAfter::after {
    content: '';
    position: absolute;
    left: 6px;
    right: 6px;
    height: 2px;
    border-radius: 1px;
    background: var(--accent);
    pointer-events: none;
  }
  li.dropBefore::before { top: -1px; }
  li.dropAfter::after { bottom: -1px; }

  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border-radius: 6px;
    text-align: left;
  }
  .item:hover { background: var(--surface-2); }
  .item.on { background: color-mix(in srgb, var(--accent) 24%, var(--surface)); }
  .item.missing { opacity: 0.5; cursor: default; }
  .ico { display: flex; color: var(--text-dim); }
  .item.on .ico { color: var(--accent-fg); }
  .label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
  .badge { flex: none; font-size: 11px; color: var(--st-new); }

  .rename {
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border-radius: 6px;
    background: var(--surface-3);
    border: 0;
    color: var(--text);
    font: inherit;
    font-size: 13px;
    outline: 1px solid var(--accent);
  }

  .grip { position: absolute; top: 0; right: -3px; width: 6px; height: 100%; cursor: col-resize; z-index: 5; touch-action: none; }
  .grip:hover { background: color-mix(in srgb, var(--accent) 40%, transparent); }
</style>
