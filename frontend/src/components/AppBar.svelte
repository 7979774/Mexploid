<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import Icon from './Icon.svelte';

  let {
    title,
    canGoUp,
    sidebarOpen,
    onsidebar,
    onback,
    onview,
    onsettings,
  }: {
    title: string;
    canGoUp: boolean;
    sidebarOpen: boolean;
    onsidebar: () => void;
    onback: () => void;
    onview: () => void;
    onsettings: () => void;
  } = $props();

  // タイトルバーを兼ねる。最大化の状態は、ウィンドウの大きさが変わるたびに確認する。
  let maximised = $state(false);
  async function refreshMaximised(): Promise<void> {
    try {
      maximised = await api.windowIsMaximised();
    } catch {
      /* 取れなくても、ボタンの絵が古いだけ */
    }
  }
  onMount(() => {
    void refreshMaximised();
    window.addEventListener('resize', refreshMaximised);
    return () => window.removeEventListener('resize', refreshMaximised);
  });

  // タイトルバーとして働く「空いている所」(背景とタイトル文字)か。ボタンの上は含めない。
  function isCaptionArea(e: MouseEvent): boolean {
    const t = e.target as HTMLElement;
    return t === e.currentTarget || t.tagName === 'H1';
  }

  // 空いている所(タイトル部分)のダブルクリックで、最大化 / 元に戻す。
  function onDblClick(e: MouseEvent): void {
    if (isCaptionArea(e)) api.windowToggleMaximise();
  }

  // 標準のウィンドウの、非クライアント領域のヒットテストの値。
  const HTMAXBUTTON = 9;

  // 画面側で描いている最大化ボタンは、OS からは右クリックが見えない。Sizer など、その右クリックで
  // 独自のメニューを出すツールのために、標準のウィンドウと同じ非クライアント領域の右クリックを送る。
  function sendNcRightClick(hit: number): void {
    void api.postNcRightClick(hit).catch(() => {
      /* 送れなくても、通常の操作には影響しない */
    });
  }

  function onMaxContextMenu(e: MouseEvent): void {
    e.preventDefault();
    sendNcRightClick(HTMAXBUTTON);
  }

  // 空いている所の右クリックで、標準のシステムメニュー(元に戻す・移動・最小化・最大化・閉じる)を出す。
  // フレームレスなので OS は出してくれない。ボタン(再スキャンなど)の上では出さない。
  function onContextMenu(e: MouseEvent): void {
    if (!isCaptionArea(e)) return;
    e.preventDefault();
    void api.showSystemMenu().catch(() => {
      /* メニューを出せなくても、操作自体はボタンでできるので、何もしない */
    });
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header ondblclick={onDblClick} oncontextmenu={onContextMenu}>
  <button
    class="icon"
    title={t(sidebarOpen ? 'appbar.hideSidebar' : 'appbar.showSidebar')}
    aria-label={t('appbar.toggleSidebar')}
    aria-pressed={sidebarOpen}
    onclick={onsidebar}
  >
    <Icon name="menu" />
  </button>
  {#if canGoUp}
    <button class="icon back" title={t('appbar.backHint')} aria-label={t('common.back')} onclick={onback}><Icon name="back" size={18} /></button>
  {/if}
  <h1 title={title}>{title}</h1>

  <button class="icon" title={t('appbar.view')} aria-label={t('appbar.view')} onclick={onview}><Icon name="layout" /></button>
  <button class="icon" title={t('appbar.settings')} aria-label={t('appbar.settings')} onclick={onsettings}><Icon name="settings" /></button>

  <!-- ウィンドウ操作(最小化・最大化・閉じる)。Windows 11 のタイトルバーと同じ並び・大きさ。 -->
  <div class="win">
    <button title={t('window.minimize')} aria-label={t('window.minimize')} onclick={() => api.windowMinimise()}>
      <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M1 6h10" stroke="currentColor" stroke-width="1.2" /></svg>
    </button>
    <button title={t(maximised ? 'window.restore' : 'window.maximize')} aria-label={t(maximised ? 'window.restore' : 'window.maximize')} oncontextmenu={onMaxContextMenu} onclick={() => api.windowToggleMaximise()}>
      {#if maximised}
        <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.2">
          <rect x="1.6" y="3.4" width="7" height="7" /><path d="M3.6 3.4V1.6h6.8v6.8H8.6" />
        </svg>
      {:else}
        <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.2">
          <rect x="1.6" y="1.6" width="8.8" height="8.8" />
        </svg>
      {/if}
    </button>
    <button class="close" title={t('common.close')} aria-label={t('common.close')} onclick={() => api.windowClose()}>
      <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M1.5 1.5l9 9M10.5 1.5l-9 9" stroke="currentColor" stroke-width="1.2" /></svg>
    </button>
  </div>
</header>

<style>
  header {
    /* Wails のフレームレスウィンドウ: この領域をドラッグするとウィンドウが動く。子の操作部品は no-drag にする。 */
    --wails-draggable: drag;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 40px;
    padding: 0 0 0 8px;
    background: var(--bar);
    color: var(--on-bar); /* バーの色に合わせて、白か黒(テーマカラーで自動的に決まる) */
  }
  header button { --wails-draggable: no-drag; }
  h1 {
    flex: 1;
    margin: 0;
    font-size: 16px;
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .icon {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    /* ホバーで丸い背景は出さず、少し落ち着いた色から、バー上の文字色(白か黒)へ変える。 */
    color: color-mix(in srgb, var(--on-bar) 78%, var(--bar));
  }
  .icon.back {
    width: 26px;
    height: 26px;
  }
  .icon:hover:not(:disabled) { color: var(--on-bar); }
  .icon:disabled { opacity: 0.8; cursor: default; }

  .win { display: flex; align-self: stretch; margin-left: 4px; }
  .win button { width: 46px; display: grid; place-items: center; }
  .win button:hover { background: var(--bar-hover); }
  .win .close:hover { background: #e81123; color: #fff; }
</style>
