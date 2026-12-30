<script lang="ts">
  import { api } from '../lib/api';
  import { LANGUAGE_NAMES, LANGUAGE_SETTINGS, t, type LanguageSetting } from '../lib/i18n.svelte';
  import type { MessageKey } from '../lib/messages';
  import { lib } from '../lib/state.svelte';
  import {
    clampInterval,
    DEFAULT_INTERVAL_MINUTES,
    isSavableEntry,
    MAX_INTERVAL_MINUTES,
    MAX_SCHEDULE_ENTRIES,
    MIN_INTERVAL_MINUTES,
    newEntry,
    toggleDay,
    toSavable,
    WEEKDAYS,
  } from '../lib/scanSchedule';
  import { SEARCH_HISTORY_LIMIT } from '../lib/searchHistory';
  import { rootKey } from '../lib/tree';
  import type { ScanSchedule, ScanScheduleMode } from '../lib/types';
  import { DEFAULT_WEB_PORT, MAX_WEB_PORT, MIN_WEB_PORT, parsePort } from '../lib/webPort';
  import Dialog from './Dialog.svelte';
  import Icon from './Icon.svelte';

  let { onclose }: { onclose: () => void } = $props();

  const s = $derived(lib.settings);

  async function addRoot(): Promise<void> {
    try {
      const p = await api.addRoot();
      if (p) await lib.reload();
    } catch (e) {
      lib.showError(t('error.addRoot'), e);
    }
  }

  async function removeRoot(p: string): Promise<void> {
    try {
      await api.removeRoot(p);
      await lib.reload();
    } catch (e) {
      lib.showError(t('error.removeRoot'), e);
    }
  }

  /** 名前欄の確定(Enter・フォーカスが外れたとき)。変わっていなければ何もしない。 */
  async function commitName(r: string, e: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    // currentTarget は await の後では null になるので、先に取っておく。
    const input = e.currentTarget;
    const v = input.value.trim();
    if (v === (lib.rootNames[r] ?? '')) {
      input.value = v;
      return;
    }
    await lib.setRootName(r, v);
    // 保存に失敗しても、欄を保存済みの内容に戻して、表示とのずれを残さない。
    input.value = lib.rootNames[r] ?? '';
  }

  function onNameKey(r: string, e: KeyboardEvent & { currentTarget: HTMLInputElement }): void {
    if (e.key === 'Enter') {
      e.currentTarget.blur();
    } else if (e.key === 'Escape') {
      // 入力の取り消し。ダイアログを閉じる Escape とは別に扱う(もう一度押すと閉じる)。
      e.stopPropagation();
      e.currentTarget.value = lib.rootNames[r] ?? '';
      e.currentTarget.blur();
    }
  }

  // ---- スキャンのタイミング ----

  const modes: { id: ScanScheduleMode; label: MessageKey }[] = [
    { id: 'off', label: 'schedule.off' },
    { id: 'interval', label: 'schedule.interval' },
    { id: 'times', label: 'schedule.times' },
  ];

  // 編集中の定期スキャンの設定。曜日が空・時刻が空の行も、直せるように画面には残す(保存には入れない)。
  let schedule = $state<ScanSchedule>({ mode: 'off', intervalMinutes: DEFAULT_INTERVAL_MINUTES, times: [] });
  let scheduleLoaded = false;
  $effect(() => {
    // 保存済みの設定が読めたら、最初の1回だけ、編集中の内容へ写す(その後は、編集中の内容を保存済みで上書きしない)。
    if (scheduleLoaded || !s) return;
    scheduleLoaded = true;
    schedule = structuredClone($state.snapshot(s.scanSchedule));
  });

  async function saveSchedule(): Promise<void> {
    try {
      await api.setScanSchedule(toSavable(schedule));
      await lib.loadSettings();
    } catch (e) {
      lib.showError(t('error.saveSchedule'), e);
    }
  }

  function setMode(m: ScanScheduleMode): void {
    schedule.mode = m;
    void saveSchedule();
  }

  function commitInterval(e: Event & { currentTarget: HTMLInputElement }): void {
    const v = clampInterval(e.currentTarget.valueAsNumber);
    schedule.intervalMinutes = v;
    e.currentTarget.value = String(v);
    void saveSchedule();
  }

  function addEntry(): void {
    if (schedule.times.length >= MAX_SCHEDULE_ENTRIES) return;
    schedule.times.push(newEntry());
    void saveSchedule();
  }

  function removeEntry(i: number): void {
    schedule.times.splice(i, 1);
    void saveSchedule();
  }

  function toggleEntryDay(i: number, day: number): void {
    schedule.times[i].days = toggleDay(schedule.times[i].days, day);
    void saveSchedule();
  }

  function setEntryTime(i: number, time: string): void {
    schedule.times[i].time = time;
    void saveSchedule();
  }

  /** スタートアップへの登録・解除。登録し直し(場所が古いとき)にも使う。保存後に、状態を読み直す。 */
  async function setStartup(enabled: boolean): Promise<void> {
    try {
      await api.setStartup(enabled);
    } catch (e) {
      lib.showError(t('error.setStartup'), e);
    }
    // 失敗したときも、チェックの表示を、実際の登録の状態に戻すため、読み直す。
    await lib.loadSettings();
  }

  async function setAutoScan(enabled: boolean): Promise<void> {
    try {
      await api.setAutoScan(enabled);
      await lib.loadSettings();
    } catch (e) {
      lib.showError(t('error.setAutoScan'), e);
    }
  }

  async function setScanOptions(includeHidden: boolean, respectNoMedia: boolean): Promise<void> {
    try {
      await api.setScanOptions(includeHidden, respectNoMedia);
      await lib.loadSettings();
    } catch (e) {
      lib.showError(t('error.setScanOptions'), e);
    }
  }

  async function pickPlayer(): Promise<void> {
    try {
      if (await api.pickPlayer()) await lib.loadSettings();
    } catch (e) {
      lib.showError(t('error.setPlayer'), e);
    }
  }

  /** ポート欄の確定。不正な値なら保存せず、欄を保存済みの値に戻す。 */
  async function commitWebPort(e: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    // currentTarget は await の後では null になるので、先に取っておく。
    const input = e.currentTarget;
    const port = parsePort(input.valueAsNumber);
    if (port === null) {
      lib.showToast(t('settings.portRange', { min: MIN_WEB_PORT, max: MAX_WEB_PORT }), 'error');
    } else {
      try {
        await api.setWebPort(port);
        await lib.loadSettings();
      } catch (err) {
        lib.showError(t('error.setPort'), err);
      }
    }
    input.value = String(lib.settings?.webPort ?? DEFAULT_WEB_PORT);
  }

  async function pickFfmpeg(): Promise<void> {
    try {
      if (await api.pickFfmpeg()) await lib.loadSettings();
    } catch (e) {
      lib.showError(t('error.setFfmpeg'), e);
    }
  }
</script>

<Dialog title={t('appbar.settings')} width={720} {onclose}>
  <section>
    <h3>{t('settings.libraryFolders')}</h3>
    {#if lib.roots.length === 0}
      <p class="empty">{t('settings.noFolders')}</p>
    {:else}
      <ul>
        {#each lib.roots as r (r)}
          <li>
            <Icon name="folder" size={22} />
            <div class="root">
              <input
                class="nameInput"
                type="text"
                maxlength="60"
                aria-label={t('settings.rootNameAria', { path: r })}
                placeholder={lib.tree.byId.get(rootKey(r))?.label || t('settings.rootNamePlaceholder')}
                value={lib.rootNames[r] ?? ''}
                onchange={(e) => commitName(r, e)}
                onkeydown={(e) => onNameKey(r, e)}
              />
              <span class="path" title={r}>{r}</span>
            </div>
            <button class="rm" title={t('settings.removeRoot')} aria-label={t('settings.removeRoot')} onclick={() => removeRoot(r)}><Icon name="close" size={18} /></button>
          </li>
        {/each}
      </ul>
    {/if}
    <button class="btn" onclick={addRoot}><Icon name="add" size={18} />{t('settings.addRoot')}</button>
    <label class="switch">
      <span>{t('settings.autoScan')}</span>
      <input type="checkbox" checked={s?.autoScan ?? true} onchange={(e) => setAutoScan(e.currentTarget.checked)} />
    </label>
    <p class="hint">{t('settings.autoScanHint')}</p>
    <label class="switch">
      <span>{t('settings.includeHidden')}</span>
      <input
        type="checkbox"
        checked={s?.includeHidden ?? false}
        onchange={(e) => setScanOptions(e.currentTarget.checked, s?.respectNoMedia ?? true)}
      />
    </label>
    <label class="switch">
      <span>{t('settings.respectNoMedia')}</span>
      <input
        type="checkbox"
        checked={s?.respectNoMedia ?? true}
        onchange={(e) => setScanOptions(s?.includeHidden ?? false, e.currentTarget.checked)}
      />
    </label>
    <p class="hint">{t('settings.rescanOnChange')}</p>
  </section>

  <section>
    <h3>{t('settings.schedule')}</h3>
    <div class="modes" role="radiogroup" aria-label={t('settings.scheduleMode')}>
      {#each modes as m (m.id)}
        <label class="radio">
          <input type="radio" name="scanMode" value={m.id} checked={schedule.mode === m.id} onchange={() => setMode(m.id)} />
          {t(m.label)}
        </label>
      {/each}
    </div>

    {#if schedule.mode === 'interval'}
      <label class="switch">
        <span>{t('settings.intervalLabel')}</span>
        <span class="unit">
          <input
            class="num"
            type="number"
            min={MIN_INTERVAL_MINUTES}
            max={MAX_INTERVAL_MINUTES}
            step="1"
            aria-label={t('settings.intervalAria')}
            value={schedule.intervalMinutes}
            onchange={commitInterval}
          />{t('settings.intervalUnit')}
        </span>
      </label>
      <p class="hint">{t('settings.intervalHint', { min: MIN_INTERVAL_MINUTES })}</p>
    {:else if schedule.mode === 'times'}
      <ul class="entries">
        {#each schedule.times as entry, i (i)}
          <li>
            <div class="days" role="group" aria-label={t('settings.weekdays')}>
              {#each WEEKDAYS as w (w.value)}
                <button class="day" class:on={entry.days.includes(w.value)} aria-pressed={entry.days.includes(w.value)} onclick={() => toggleEntryDay(i, w.value)}>{t(w.label)}</button>
              {/each}
            </div>
            <input class="time" type="time" aria-label={t('settings.timeAria')} value={entry.time} onchange={(e) => setEntryTime(i, e.currentTarget.value)} />
            {#if !isSavableEntry(entry)}
              <span class="warn">{t(entry.days.length === 0 ? 'settings.pickDays' : 'settings.enterTime')}</span>
            {/if}
            <button class="rm" title={t('settings.removeTime')} aria-label={t('settings.removeTime')} onclick={() => removeEntry(i)}><Icon name="close" size={18} /></button>
          </li>
        {/each}
      </ul>
      <button class="btn" disabled={schedule.times.length >= MAX_SCHEDULE_ENTRIES} onclick={addEntry}><Icon name="add" size={18} />{t('settings.addTime')}</button>
      <p class="hint">{t('settings.missedTimesHint')}</p>
    {/if}
  </section>

  {#if s?.startup.supported}
    <section>
      <h3>{t('settings.startup')}</h3>
      <label class="switch">
        <span>{t('settings.startupLabel')}</span>
        <input type="checkbox" checked={s.startup.enabled} onchange={(e) => setStartup(e.currentTarget.checked)} />
      </label>
      <p class="hint">{t('settings.startupHint')}</p>
      {#if s.startup.enabled && s.startup.needsUpdate}
        <p class="stale">
          {t('settings.startupStale')}
          <button class="btn" onclick={() => setStartup(true)}>{t('settings.startupReregister')}</button>
        </p>
      {/if}
    </section>
  {/if}

  <section>
    <h3>{t('settings.player')}</h3>
    <div class="field">
      <span class="path" title={s?.playerPath}>{s?.playerPath || t('settings.notSet')}</span>
      <button class="btn" onclick={pickPlayer}>{t('settings.change')}</button>
    </div>
    <p class="hint">{t('settings.playerHint')}</p>
    <label class="switch">
      <span>{t('settings.webPort')}</span>
      <input
        class="num port"
        type="number"
        min={MIN_WEB_PORT}
        max={MAX_WEB_PORT}
        step="1"
        aria-label={t('settings.webPort')}
        value={s?.webPort ?? DEFAULT_WEB_PORT}
        onchange={commitWebPort}
      />
    </label>
    <p class="hint">{t('settings.webPortHint', { port: DEFAULT_WEB_PORT })}</p>
  </section>

  <section>
    <h3>{t('settings.playback')}</h3>
    <label class="switch">
      <span>{t('settings.autoPlayNext')}</span>
      <input type="checkbox" checked={lib.view.autoPlayNext} onchange={(e) => lib.setAutoPlayNext(e.currentTarget.checked)} />
    </label>
  </section>

  <section>
    <h3>{t('settings.search')}</h3>
    <label class="switch">
      <span>{t('settings.historyMax')}</span>
      <input
        class="num"
        type="number"
        min="0"
        max={SEARCH_HISTORY_LIMIT}
        step="1"
        value={lib.view.searchHistoryMax}
        onchange={(e) => (e.currentTarget.value = String(lib.setSearchHistoryMax(e.currentTarget.valueAsNumber)))}
      />
    </label>
    <p class="hint">{t('settings.historyHint', { max: SEARCH_HISTORY_LIMIT })}</p>
  </section>

  <section>
    <h3>{t('settings.ffmpeg')}</h3>
    <div class="field">
      <span class="path" title={s?.ffmpegPath}>{s?.ffmpegPath || t('settings.ffmpegNotFound')}</span>
      <button class="btn" onclick={pickFfmpeg}>{t('settings.change')}</button>
    </div>
    <p class="hint">{t('settings.ffmpegHint')}</p>
  </section>

  <section>
    <h3>{t('settings.language')}</h3>
    <label class="switch">
      <span>{t('settings.languageLabel')}</span>
      <select class="select" value={s?.language ?? 'auto'} onchange={(e) => lib.setLanguageSetting(e.currentTarget.value as LanguageSetting)}>
        {#each LANGUAGE_SETTINGS as l (l)}
          <option value={l}>{l === 'auto' ? t('settings.languageAuto') : LANGUAGE_NAMES[l]}</option>
        {/each}
      </select>
    </label>
  </section>

  <section>
    <h3>{t('settings.dataFolder')}</h3>
    <div class="field"><span class="path" title={s?.dataDir}>{s?.dataDir ?? ''}</span></div>
    <p class="hint">{t('settings.dataFolderHint')}</p>
  </section>

  {#snippet actions()}
    <button class="btn primary" onclick={onclose}>{t('common.close')}</button>
  {/snippet}
</Dialog>

<style>
  section { padding: 10px 0 14px; border-bottom: 1px solid var(--border); }
  section:last-of-type { border-bottom: 0; }
  h3 { margin: 0 0 10px; font-size: 15px; font-weight: 500; color: var(--text-dim); }
  ul { list-style: none; margin: 0 0 10px; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  li { display: flex; align-items: center; gap: 10px; padding: 6px 8px 6px 12px; border-radius: 8px; background: var(--hover-tint); }
  .root { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .path { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; user-select: text; }
  .root .path { flex: none; font-size: 12px; color: var(--text-dim); }
  .nameInput {
    width: 100%;
    height: 30px;
    padding: 0 8px;
    border-radius: 6px;
    border: 1px solid transparent;
    background: transparent;
    color: var(--text);
    font: inherit;
  }
  .nameInput:hover { border-color: var(--border); }
  .nameInput:focus { border-color: var(--accent); background: var(--bg); outline: none; }
  .nameInput::placeholder { color: var(--text-dim); }
  .rm { width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; color: var(--text-dim); }
  .rm:hover { color: var(--danger); }
  .field { display: flex; align-items: center; gap: 12px; padding: 4px 4px 4px 12px; border-radius: 8px; background: var(--hover-tint); }
  .switch { display: flex; align-items: center; justify-content: space-between; height: 44px; margin-top: 6px; cursor: pointer; }
  input[type='checkbox'] { width: 18px; height: 18px; accent-color: var(--accent); }
  select.select { height: 30px; padding: 0 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font: inherit; }
  input.num { width: 72px; height: 30px; padding: 0 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font: inherit; text-align: right; }
  input.num:focus { border-color: var(--accent); outline: none; }
  input.num.port { width: 96px; }
  input.num:disabled { opacity: 0.45; }
  .unit { display: inline-flex; align-items: center; gap: 6px; flex: none; }

  .modes { display: flex; gap: 20px; padding: 6px 4px 2px; }
  .radio { display: inline-flex; align-items: center; gap: 6px; cursor: pointer; }
  input[type='radio'] { width: 16px; height: 16px; accent-color: var(--accent); }

  .entries { list-style: none; margin: 8px 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .entries li { display: flex; align-items: center; gap: 10px; padding: 6px 8px 6px 12px; border-radius: 8px; background: var(--hover-tint); }
  .days { display: flex; gap: 4px; }
  .day { width: 30px; height: 30px; border-radius: 50%; font-size: 13px; background: var(--surface-3); color: var(--text-dim); }
  .day.on { background: var(--accent); color: var(--on-accent); }
  input.time { height: 30px; padding: 0 8px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font: inherit; }
  input.time:focus { border-color: var(--accent); outline: none; }
  .warn { flex: 1; font-size: 12px; color: var(--danger); }
  .stale { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; margin: 8px 0 0; font-size: 12.5px; line-height: 1.6; color: var(--danger); }
  .entries .rm { margin-left: auto; }
  .btn:disabled { opacity: 0.45; cursor: default; }
  .empty, .hint { margin: 0 0 10px; font-size: 13px; color: var(--text-dim); line-height: 1.6; }
  .hint { margin: 8px 0 0; }
  .btn { height: 36px; padding: 0 16px; border-radius: 8px; font-weight: 600; display: inline-flex; align-items: center; gap: 6px; color: var(--accent-fg); }
  .btn:hover { background: var(--hover-tint); }
  .btn.primary { color: var(--accent-fg); height: 38px; }
</style>
