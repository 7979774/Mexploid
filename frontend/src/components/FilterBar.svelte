<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import type { MessageKey } from '../lib/messages';
  import type { StatusFilter } from '../lib/types';
  import Icon from './Icon.svelte';

  let {
    filter,
    counts,
    search = $bindable(''),
    searchInput = $bindable(),
    history,
    onfilter,
    onsubmit,
    onpick,
    onremove,
    onclear,
  }: {
    filter: StatusFilter;
    counts: Record<StatusFilter, number>;
    search: string;
    /** Ctrl+F で検索ボックスにフォーカスするため、親から入力欄を参照できるようにする。 */
    searchInput?: HTMLInputElement;
    /** 検索履歴(新しい順)。 */
    history: readonly string[];
    onfilter: (f: StatusFilter) => void;
    /** 検索ボックスで Enter が押された(いまの検索語を履歴に残す)。 */
    onsubmit: () => void;
    /** 履歴の1件が選ばれた。 */
    onpick: (keyword: string) => void;
    onremove: (keyword: string) => void;
    onclear: () => void;
  } = $props();

  // 履歴の一覧は、検索ボックスにフォーカスがあり、入力が空のときだけ出す(入力中は邪魔になるため)。
  let focused = $state(false);
  let active = $state(-1);
  const open = $derived(focused && search === '' && history.length > 0);
  $effect(() => {
    if (!open) active = -1;
  });

  function onKeydown(e: KeyboardEvent): void {
    // 日本語入力の変換を確定する Enter では、検索の確定とみなさない。
    if (e.isComposing || e.keyCode === 229) return;
    if (e.key === 'Enter') {
      if (open && active >= 0) onpick(history[active]);
      else onsubmit();
    } else if (open && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      e.preventDefault();
      const n = history.length;
      if (e.key === 'ArrowDown') active = active + 1 >= n ? 0 : active + 1;
      else active = active <= 0 ? n - 1 : active - 1;
    }
  }

  const searchHint = $derived(t('search.hint'));

  // 個々の動画のバッジ(StatusPill)と、同じ「空の丸→半分塗り→チェック」の見た目を使う
  // (「すべて」だけは対応するアイコンが無いので、文字のまま)。
  const chips: { id: StatusFilter; label: MessageKey }[] = [
    { id: 'all', label: 'filter.all' },
    { id: 'unwatched', label: 'watch.unwatched' },
    { id: 'inProgress', label: 'watch.inProgress' },
    { id: 'watched', label: 'watch.watched' },
  ];
</script>

<div class="bar">
  {#each chips as c (c.id)}
    <button class="chip" class:on={filter === c.id} onclick={() => onfilter(c.id)}>
      {#if c.id === 'watched'}
        <Icon name="check" size={13} />
      {:else if c.id === 'unwatched'}
        <i class="dot unwatched"></i>
      {:else if c.id === 'inProgress'}
        <i class="dot inProgress"></i>
      {/if}
      {t(c.label)}<span class="n">{counts[c.id]}</span>
    </button>
  {/each}

  <div class="searchWrap">
    <label class="search" title={searchHint}>
      <Icon name="search" size={16} />
      <input
        bind:this={searchInput}
        bind:value={search}
        type="search"
        aria-label={searchHint}
        autocomplete="off"
        onfocus={() => (focused = true)}
        onblur={() => (focused = false)}
        onkeydown={onKeydown}
      />
      {#if search}
        <button class="clear" title={t('search.clearHint')} aria-label={t('search.clear')} onclick={() => (search = '')}><Icon name="close" size={14} /></button>
      {/if}
    </label>
    {#if open}
      <!-- 一覧の操作で入力欄のフォーカスが外れて、一覧が閉じてしまわないよう、押した瞬間の既定動作(フォーカス移動)を止める。 -->
      <div class="history" role="listbox" tabindex="-1" aria-label={t('search.history')} onmousedown={(e) => e.preventDefault()}>
        <div class="head">{t('search.history')}</div>
        {#each history as k, i (k)}
          <div class="item" class:active={i === active} role="option" aria-selected={i === active}>
            <button class="pick" title={k} onclick={() => onpick(k)}>
              <Icon name="clock" size={14} /><span class="kw">{k}</span>
            </button>
            <button class="del" title={t('search.remove')} aria-label={t('search.removeAria', { keyword: k })} onclick={() => onremove(k)}>
              <Icon name="close" size={13} />
            </button>
          </div>
        {/each}
        <button class="clearAll" onclick={onclear}>{t('search.clearHistory')}</button>
      </div>
    {/if}
  </div>
</div>

<style>
  .bar { display: flex; align-items: center; gap: 8px; padding: 8px 16px 6px; }

  /* 検索ボックス: フィルタバーの右端(margin-left: auto で右へ寄せる)。チップと同じ高さ・丸みにそろえる。
     プレースホルダーの文字は無く(アイコンだけ)、ヒントは title(ホバー)と aria-label に持たせている。
     狭いウィンドウでは、チップより先に縮む(下限 90px)。 */
  .searchWrap { position: relative; flex: 0 1 160px; min-width: 90px; margin-left: auto; }
  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    box-sizing: border-box;
    width: 100%;
    height: 24px;
    padding: 0 6px 0 10px;
    border-radius: 12px;
    background: var(--surface-2);
    color: var(--text-dim);
  }
  .search:hover { background: var(--surface-3); }
  .search:focus-within { background: var(--surface-3); outline: 1px solid var(--accent); }
  input {
    flex: 1;
    min-width: 0;
    background: none;
    border: 0;
    color: var(--text);
    font: inherit;
    font-size: 13px;
    outline: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  input::placeholder { color: var(--text-dim); }
  input::-webkit-search-cancel-button { display: none; }
  .clear { width: 20px; height: 20px; border-radius: 50%; display: grid; place-items: center; color: var(--text-dim); }
  .clear:hover { color: var(--accent-fg); }

  /* 検索履歴の一覧: 検索ボックスの下、右端をそろえて出す。一覧より手前に重ねる。 */
  .history {
    position: absolute;
    top: calc(100% + 4px);
    right: 0;
    z-index: 30;
    width: max(100%, 260px);
    padding: 4px;
    border-radius: 10px;
    background: var(--surface-3);
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
  }
  .head { padding: 4px 8px 6px; font-size: 11px; color: var(--text-dim); }
  .item { display: flex; align-items: center; border-radius: 6px; }
  .item:hover, .item.active { background: var(--hover-tint); }
  .pick { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; height: 28px; padding: 0 8px; text-align: left; font-size: 13px; color: var(--text); }
  .pick :global(svg) { flex: none; color: var(--text-dim); }
  .kw { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .del { flex: none; width: 24px; height: 24px; margin-right: 2px; border-radius: 50%; display: grid; place-items: center; color: var(--text-dim); }
  .del:hover { color: var(--danger); }
  .clearAll { width: 100%; height: 28px; margin-top: 2px; border-top: 1px solid var(--border); font-size: 12px; color: var(--text-dim); }
  .clearAll:hover { color: var(--accent-fg); }

  .chip {
    height: 24px;
    padding: 0 10px;
    border-radius: 12px;
    background: var(--surface-2);
    font-size: 12px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .chip:hover { background: var(--surface-3); }
  .chip.on { background: var(--accent); color: var(--on-accent); }
  .n { font-size: 10px; opacity: 0.75; }
  /* StatusPill と同じ見た目: 未視聴=空の丸、途中=半分塗り、視聴済み=チェック(Icon 側)。 */
  .dot { width: 7px; height: 7px; border-radius: 50%; background: currentColor; flex: none; }
  .dot.unwatched { background: none; box-shadow: inset 0 0 0 1.5px currentColor; }
  .dot.inProgress { background: linear-gradient(90deg, currentColor 50%, transparent 50%); box-shadow: inset 0 0 0 1.5px currentColor; }
</style>
