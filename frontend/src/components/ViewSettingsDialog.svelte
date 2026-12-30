<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '../lib/i18n.svelte';
  import type { MessageKey } from '../lib/messages';
  import { lib } from '../lib/state.svelte';
  import {
    addSavedFont,
    applyFont,
    applyTheme,
    BASE_PRESETS,
    DEFAULT_ACCENT_COLOR,
    DEFAULT_BASE_COLOR,
    DEFAULT_FONT_FAMILY,
    DEFAULT_THEME_COLOR,
    THEME_PRESETS,
  } from '../lib/theme';
  import { listInstalledFontFamilies } from '../lib/localFonts';
  import { gapIndex, isNoopGap, moveItem } from '../lib/reorder';
  import {
    cloneViewSettings,
    themeOf,
    SORT_KEYS,
    type ColumnVisibility,
    type DisplayMode,
    type Layout,
    type MetaKey,
    type SortKey,
  } from '../lib/viewSettings';
  import ColorPicker from './ColorPicker.svelte';
  import Dialog from './Dialog.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  let { onclose }: { onclose: () => void } = $props();

  // 「完了」を押すまで反映しない(キャンセルできるように、コピーを編集する)。
  let draft = $state(cloneViewSettings(lib.view));

  // テーマカラー・フォントは、選んだ時点で画面に反映する(プレビュー)。「完了」で確定し、閉じる/キャンセルでは、保存済みの状態に戻す。
  $effect(() => {
    applyTheme(themeOf(draft));
    applyFont(draft.fontFamily);
  });
  onMount(() => {
    // 「追加」を押した瞬間にネイティブの一覧(showPicker)を開けるよう、開いた時点で先に取得しておく
    // (クリックの直後に await を挟むと、ブラウザが showPicker を拒否することがあるため)。
    void loadInstalledFonts();
    return () => {
      applyTheme(themeOf(lib.view));
      applyFont(lib.view.fontFamily);
    };
  });

  // 「追加」をもう一度押しても開けなかったとき(showPicker 未対応・失敗)だけの代替表示。
  let pickingFont = $state(false);
  // インストール済みフォントの一覧。取得前は null、取得できなければ空配列(未対応・未許可の案内を出す)。
  let installedFonts: string[] | null = $state(null);
  let loadingFonts = $state(false);
  let addFontSelect = $state<HTMLSelectElement>();

  async function loadInstalledFonts(): Promise<void> {
    if (installedFonts !== null || loadingFonts) return;
    loadingFonts = true;
    installedFonts = (await listInstalledFontFamilies()) ?? [];
    loadingFonts = false;
  }

  /** 「追加」タイル: 取得済みなら、その場でネイティブの一覧を開く。まだなら取得してから開く。
   *  開けなかった(未対応・許可されていない等)ときは、下に一覧・案内を出す従来の表示にする。 */
  async function onAddFontClick(): Promise<void> {
    if (installedFonts === null) await loadInstalledFonts();
    if (!installedFonts || installedFonts.length === 0) {
      pickingFont = true;
      return;
    }
    try {
      addFontSelect?.showPicker();
    } catch {
      pickingFont = true;
    }
  }

  /** フォント名を CSS の font-family 値にする(万一取得できなくても文字が出るよう、総称フォントを添える)。 */
  function fontCss(family: string): string {
    return `'${family.replace(/'/g, "\\'")}', sans-serif`;
  }

  /** 「その他」で選んだフォントを、履歴に足して選択し、一覧は閉じる(以後はタイルとして並ぶ)。 */
  function pickFont(family: string): void {
    draft.fontHistory = addSavedFont(draft.fontHistory, family);
    draft.fontFamily = fontCss(family);
    pickingFont = false;
  }
  function forgetFont(family: string, e: Event): void {
    e.preventDefault();
    e.stopPropagation();
    draft.fontHistory = draft.fontHistory.filter((f) => f !== family);
  }

  const displays: { id: DisplayMode; label: MessageKey; icon: IconName }[] = [
    { id: 'allFolders', label: 'view.display.allFolders', icon: 'allFolders' },
    { id: 'files', label: 'view.display.files', icon: 'file' },
    { id: 'folders', label: 'view.display.folders', icon: 'folderOpen' },
  ];
  const layouts: { id: Layout; label: MessageKey; icon: IconName }[] = [
    { id: 'list', label: 'view.layout.list', icon: 'list' },
    { id: 'grid', label: 'view.layout.grid', icon: 'grid' },
  ];
  const sorts: Record<SortKey, { label: MessageKey; icon: IconName }> = {
    title: { label: 'view.sort.title', icon: 'title' },
    date: { label: 'view.item.date', icon: 'calendar' },
    lastPlayed: { label: 'view.item.lastPlayed', icon: 'clock' },
    duration: { label: 'view.item.duration', icon: 'play' },
    size: { label: 'view.item.size', icon: 'storage' },
    resolution: { label: 'view.item.resolution', icon: 'hd' },
  };

  type Tab = 'list' | 'look';
  const tabs: { id: Tab; label: MessageKey }[] = [
    { id: 'list', label: 'view.tab.list' },
    { id: 'look', label: 'view.tab.look' },
  ];
  let tab = $state<Tab>('list');
  // 項目は、一覧(リスト)の行で表示される場所ごとに、実際の表示順(FileRow の左から右・上から下)で並べる。
  // 補足の行だけは、項目が複数あるので、ドラッグで並び順を変えられる。
  type Item = { id: keyof ColumnVisibility; label: MessageKey };
  const groupsBefore: { label: MessageKey; items: Item[] }[] = [
    { label: 'view.group.thumbnail', items: [{ id: 'thumbnail', label: 'view.group.thumbnail' }, { id: 'thumbDuration', label: 'view.item.thumbDuration' }] },
    { label: 'view.group.title', items: [{ id: 'titleExtension', label: 'view.item.extension' }] },
    { label: 'view.group.path', items: [{ id: 'path', label: 'view.item.path' }] },
  ];
  const groupAfter: { label: MessageKey; items: Item[] } = { label: 'view.group.right', items: [{ id: 'lastPlayed', label: 'view.item.lastPlayed' }] };
  const metaLabels: Record<MetaKey, MessageKey> = {
    duration: 'view.item.duration',
    resolution: 'view.item.resolution',
    fps: 'view.item.fps',
    size: 'view.item.size',
    fileType: 'view.item.fileType',
    date: 'view.item.date',
  };

  // ---- 補足の行のドラッグ ----
  // つまみを押したらポインターを捕まえ、動かしている間は、指しているすき間(項目の間の位置)を追う。
  // 離した時点で、そのすき間へ移す。(HTML5 のドラッグ&ドロップは使わない。WebView2 の既定の
  // ドロップ処理と混ざらず、動きも素直なため)
  let metaChipsEl = $state<HTMLElement>();
  let drag = $state<{ from: number; gap: number | null } | null>(null);

  function onHandleDown(i: number, e: PointerEvent): void {
    if (e.button !== 0) return;
    e.preventDefault(); // 文字の選択を始めない
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    drag = { from: i, gap: null };
  }
  function onHandleMove(e: PointerEvent): void {
    if (!drag || !metaChipsEl) return;
    const boxes = [...metaChipsEl.querySelectorAll<HTMLElement>('.metaChip')].map((el) => el.getBoundingClientRect());
    const g = gapIndex(boxes, e.clientX, e.clientY);
    if (g !== null) drag.gap = g;
  }
  function onHandleUp(): void {
    if (!drag) return;
    if (drag.gap !== null && !isNoopGap(drag.from, drag.gap)) draft.metaOrder = moveItem(draft.metaOrder, drag.from, drag.gap);
    drag = null;
  }
  /** すき間 g に、差し込み位置の印を出すか(並びが変わらない位置には出さない)。 */
  function showGap(g: number): boolean {
    return drag !== null && drag.gap === g && !isNoopGap(drag.from, g);
  }

  async function done(): Promise<void> {
    await lib.applyView(draft);
    onclose();
  }
</script>

<Dialog title={t('appbar.view')} width={760} {onclose}>
  {#snippet header()}
    <div class="tabs" role="tablist">
      {#each tabs as tb (tb.id)}
        <button role="tab" class:on={tab === tb.id} aria-selected={tab === tb.id} onclick={() => (tab = tb.id)}>{t(tb.label)}</button>
      {/each}
    </div>
  {/snippet}

  {#if tab === 'list'}
  <section>
    <h3>{t('view.displayMode')}</h3>
    <div class="chips">
      {#each displays as d (d.id)}
        <button class="chip" class:on={draft.display === d.id} onclick={() => (draft.display = d.id)}>
          <Icon name={d.icon} size={18} /><span>{t(d.label)}</span>
        </button>
      {/each}
    </div>
  </section>

  <section>
    <h3>{t('view.layout')}</h3>
    <div class="chips">
      {#each layouts as l (l.id)}
        <button class="chip" class:on={draft.layout === l.id} onclick={() => (draft.layout = l.id)}>
          <Icon name={l.icon} size={18} /><span>{t(l.label)}</span>
        </button>
      {/each}
    </div>
  </section>

  <section>
    <h3>{t('view.sort')}</h3>
    <div class="chips">
      {#each SORT_KEYS as k (k)}
        <button class="chip" class:on={draft.sortKey === k} onclick={() => (draft.sortKey = k)}>
          <Icon name={sorts[k].icon} size={18} /><span>{t(sorts[k].label)}</span>
        </button>
      {/each}
    </div>
    <div class="seg">
      <button class:on={!draft.sortDesc} onclick={() => (draft.sortDesc = false)}><Icon name="up" size={16} />{t('view.ascending')}</button>
      <button class:on={draft.sortDesc} onclick={() => (draft.sortDesc = true)}><Icon name="down" size={16} />{t('view.descending')}</button>
    </div>
  </section>

  <section>
    <h3>{t('view.items')}</h3>
    {#snippet group(g: { label: MessageKey; items: Item[] })}
      <div class="group">
        <span class="glabel">{t(g.label)}</span>
        <div class="gitems">
          {#each g.items as c (c.id)}
            <label><input type="checkbox" bind:checked={draft.columns[c.id]} /> {t(c.label)}</label>
          {/each}
        </div>
      </div>
    {/snippet}
    <div class="groups">
      {#each groupsBefore as g (g.label)}{@render group(g)}{/each}
      <div class="group">
        <span class="glabel">{t('view.group.meta')}</span>
        <div class="gitems metaChips" class:dragging={drag !== null} bind:this={metaChipsEl}>
          {#each draft.metaOrder as k, i (k)}
            <div
              class="metaChip"
              class:lifted={drag?.from === i}
              class:dropBefore={showGap(i)}
              class:dropAfter={i === draft.metaOrder.length - 1 && showGap(draft.metaOrder.length)}
            >
              <span
                class="handle"
                role="button"
                tabindex="-1"
                aria-label={t('view.dragItemAria', { name: t(metaLabels[k]) })}
                title={t('view.dragHint')}
                onpointerdown={(e) => onHandleDown(i, e)}
                onpointermove={onHandleMove}
                onpointerup={onHandleUp}
                onpointercancel={() => (drag = null)}
              >
                <Icon name="dragHandle" size={16} />
              </span>
              <label><input type="checkbox" bind:checked={draft.columns[k]} /> {t(metaLabels[k])}</label>
            </div>
          {/each}
        </div>
      </div>
      {@render group(groupAfter)}
    </div>
    <p class="hint">{t('view.metaHint')}</p>
  </section>
  {:else}
  <section>
    <h3>{t('view.themeColors')}</h3>
    <ColorPicker label={t('view.color.base')} presets={BASE_PRESETS} bind:value={draft.baseColor} fallback={DEFAULT_BASE_COLOR} defaultColor={DEFAULT_BASE_COLOR} bind:saved={draft.savedColors} />
    <ColorPicker label={t('view.color.main')} presets={THEME_PRESETS} bind:value={draft.themeColor} fallback={DEFAULT_THEME_COLOR} defaultColor={DEFAULT_THEME_COLOR} bind:saved={draft.savedColors} />
    <ColorPicker label={t('view.color.accent')} presets={THEME_PRESETS} bind:value={draft.accentColor} fallback={draft.themeColor} defaultColor={DEFAULT_ACCENT_COLOR} bind:saved={draft.savedColors} />
    <p class="hint">{t('view.colorHint')}</p>
  </section>

  <section>
    <h3>{t('view.font')}</h3>
    <div class="tiles wrap fonts">
      {#each draft.fontHistory as name (name)}
        <button
          class="tile font"
          class:on={draft.fontFamily === fontCss(name)}
          style={`font-family: '${name}'`}
          title={t('view.fontHint', { name })}
          onclick={() => pickFont(name)}
          oncontextmenu={(e) => forgetFont(name, e)}
        >
          <span class="sample">Aa あ</span><span>{name}</span>
        </button>
      {/each}
      <span class="tile font addFont">
        <!-- 見えないが実在する select。表のボタンから showPicker() で直接開く(取得済みなら、追加を押した瞬間に一覧が開く)。 -->
        <select
          bind:this={addFontSelect}
          class="addFontNative"
          tabindex="-1"
          aria-hidden="true"
          onchange={(e) => {
            const v = e.currentTarget.value;
            e.currentTarget.selectedIndex = -1;
            if (v) pickFont(v);
          }}
        >
          {#if installedFonts}
            {#each installedFonts as f (f)}<option value={f} style={`font-family: '${f}'`}>{f}</option>{/each}
          {/if}
        </select>
        <button class="addFontBtn" onclick={onAddFontClick}>
          <Icon name="add" size={20} /><span>{t('view.addFont')}</span>
        </button>
      </span>
      <button class="reset font" onclick={() => (draft.fontFamily = DEFAULT_FONT_FAMILY)} disabled={draft.fontFamily === DEFAULT_FONT_FAMILY}>{t('common.resetDefault')}</button>
    </div>
    {#if pickingFont}
      {#if loadingFonts}
        <p class="hint">{t('view.loadingFonts')}</p>
      {:else if installedFonts && installedFonts.length > 0}
        <select class="fontSelect" onchange={(e) => pickFont(e.currentTarget.value)}>
          <option value="" disabled selected>{t('view.pickFont')}</option>
          {#each installedFonts as f (f)}
            <option value={f} style={`font-family: '${f}'`}>{f}</option>
          {/each}
        </select>
      {:else if installedFonts}
        <p class="hint">{t('view.fontsUnavailable')}</p>
      {/if}
    {/if}
  </section>
  {/if}

  {#snippet actions()}
    <button class="btn" onclick={onclose}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={done}>{t('common.done')}</button>
  {/snippet}
</Dialog>

<style>
  section { padding: 10px 0 14px; border-bottom: 1px solid var(--border); }
  section:last-of-type { border-bottom: 0; }
  h3 { margin: 0 0 10px; font-size: 15px; font-weight: 500; color: var(--text-dim); }
  .tiles { display: flex; gap: 8px; }
  .tiles.wrap { flex-wrap: wrap; }
  .tile {
    width: 112px;
    height: 84px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 6px;
    border-radius: 10px;
    font-size: 13px;
    color: var(--text);
  }
  .tile:hover { background: var(--hover-tint); }
  .tile.on { color: var(--accent-fg); background: color-mix(in srgb, var(--accent) 14%, transparent); }
  .tiles.fonts .tile.font { width: 88px; height: 64px; gap: 3px; font-size: 11px; }
  .tiles.fonts .tile.font .sample { font-size: 15px; }
  /* 「追加」タイル: 見えない select(showPicker で開く実体)の上に、見た目のボタンを重ねる。 */
  .tiles.fonts .addFont { position: relative; padding: 0; }
  .tiles.fonts .addFontNative { position: absolute; inset: 0; opacity: 0; pointer-events: none; border: 0; }
  .tiles.fonts .addFontBtn {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
  }
  .tiles.fonts .addFont:hover { background: var(--hover-tint); }
  .tiles.fonts .reset.font { align-self: center; height: 36px; padding: 0 12px; border-radius: 8px; color: var(--text-dim); font-size: 13px; }
  .tiles.fonts .reset.font:hover:not(:disabled) { background: var(--hover-tint); color: var(--text); }
  .tiles.fonts .reset.font:disabled { opacity: 0.4; cursor: default; }
  .fontSelect {
    width: 100%;
    height: 36px;
    margin-top: 10px;
    padding: 0 10px;
    border-radius: 8px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    color: var(--text);
    font: inherit;
  }
  .fontSelect:focus-visible { outline: 2px solid var(--link); outline-offset: 1px; }
  .tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--border); }
  .tabs button { height: 36px; padding: 0 16px; margin-bottom: -1px; border-bottom: 2px solid transparent; color: var(--text-dim); font-size: 14px; }
  .tabs button:hover { color: var(--text); }
  .tabs button.on { color: var(--accent-fg); border-bottom-color: var(--accent); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chip {
    height: 34px;
    padding: 0 12px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--border);
    border-radius: 8px;
    font-size: 13px;
    color: var(--text);
  }
  .chip:hover { background: var(--hover-tint); }
  .chip.on { color: var(--accent-fg); border-color: var(--accent); background: color-mix(in srgb, var(--accent) 14%, transparent); }
  .seg { display: inline-flex; margin-top: 10px; border: 1px solid var(--border); border-radius: 8px; overflow: hidden; }
  .seg button { height: 34px; padding: 0 16px; display: flex; align-items: center; justify-content: center; gap: 6px; font-size: 13px; }
  .seg button + button { border-left: 1px solid var(--border); }
  .seg button.on { color: var(--accent-fg); background: color-mix(in srgb, var(--accent) 14%, transparent); }
  .groups { display: flex; flex-direction: column; gap: 8px; }
  .group { display: flex; align-items: flex-start; gap: 12px; }
  .glabel { flex: none; width: 72px; padding-top: 7px; font-size: 12.5px; color: var(--text-dim); }
  .gitems { flex: 1; display: flex; flex-wrap: wrap; align-items: center; gap: 6px 20px; min-height: 32px; }
  .metaChips { gap: 6px 10px; }
  .metaChip {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 32px;
    padding: 0 10px 0 2px;
    border: 1px solid var(--border);
    border-radius: 8px;
  }
  .metaChip.lifted { opacity: 0.45; }
  /* 差し込み位置の印(項目の間に出す縦の線)。 */
  .metaChip.dropBefore::before,
  .metaChip.dropAfter::after {
    content: '';
    position: absolute;
    top: 3px;
    bottom: 3px;
    width: 3px;
    border-radius: 2px;
    background: var(--accent);
  }
  .metaChip.dropBefore::before { left: -7px; }
  .metaChip.dropAfter::after { right: -7px; }
  .handle { display: grid; place-items: center; width: 22px; height: 30px; color: var(--text-dim); cursor: grab; touch-action: none; }
  .handle:hover { color: var(--text); }
  .metaChips.dragging, .metaChips.dragging .handle { cursor: grabbing; }
  .hint { margin: 10px 0 0; font-size: 12.5px; line-height: 1.6; color: var(--text-dim); }
  label { display: flex; align-items: center; gap: 8px; cursor: pointer; }
  input[type='checkbox'] { width: 18px; height: 18px; accent-color: var(--accent); }
  .btn { height: 38px; padding: 0 18px; border-radius: 8px; font-weight: 600; color: var(--text-dim); }
  .btn:hover { background: var(--hover-tint); }
  .btn.primary { color: var(--accent-fg); }
</style>
