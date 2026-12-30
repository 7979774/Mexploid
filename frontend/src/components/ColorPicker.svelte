<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import { addSavedColor, normalizeThemeColor, onColor, type ThemePreset } from '../lib/theme';
  import Icon from './Icon.svelte';

  // 色を、プリセットのスウォッチか、OS の色選択(カスタム)で選ぶ。「既定に戻す」も持つ。
  let {
    label,
    presets,
    value = $bindable(),
    fallback,
    defaultColor,
    saved = $bindable([]),
  }: {
    label: string;
    presets: readonly ThemePreset[];
    value: string;
    /** 不正な入力になったときに使う色。 */
    fallback: string;
    defaultColor: string;
    /** 保存したカスタム色(新しい順)。選び終えたカスタム色が、ここに足される。 */
    saved?: string[];
  } = $props();

  const isPreset = $derived(presets.some((p) => p.color === value) || saved.includes(value));

  // いまの色が、プリセットにも保存済みにもなければ、「保存」できる。(調整の途中で、勝手に増えないよう、自動では保存しない)
  const canSave = $derived(!isPreset);

  function remember(): void {
    saved = addSavedColor(saved, value);
  }
  function forget(color: string, e: Event): void {
    e.preventDefault();
    e.stopPropagation();
    saved = saved.filter((c) => c !== color);
  }
</script>

<div class="row">
  <div class="label">{label}</div>
  <div class="swatches">
    {#each presets as p (p.color)}
      <button
        class="swatch"
        class:on={value === p.color}
        style:background={p.color}
        style:color={onColor(p.color)}
        title={t(p.name)}
        aria-label={`${label}: ${t(p.name)}`}
        aria-pressed={value === p.color}
        onclick={() => (value = p.color)}
      >
        {#if value === p.color}<Icon name="check" size={18} />{/if}
      </button>
    {/each}
    {#each saved as c (c)}
      <button
        class="swatch saved"
        class:on={value === c}
        style:background={c}
        style:color={onColor(c)}
        title={t('color.savedHint', { color: c })}
        aria-label={t('color.savedAria', { label, color: c })}
        aria-pressed={value === c}
        onclick={() => (value = c)}
        oncontextmenu={(e) => forget(c, e)}
      >
        {#if value === c}<Icon name="check" size={18} />{/if}
      </button>
    {/each}
    <!-- 好きな色(OS の色選択が開く) -->
    <label class="custom" class:on={!isPreset} title={t('color.customHint')}>
      <span class="chip" style:background={value}></span>
      <span>{t('color.custom')}</span>
      <input type="color" {value} oninput={(e) => (value = normalizeThemeColor(e.currentTarget.value, fallback))} />
    </label>
    {#if canSave}
      <button class="save" onclick={remember} title={t('color.saveHint')}>{t('color.save')}</button>
    {/if}
    <button class="reset" onclick={() => (value = defaultColor)} disabled={value === defaultColor}>{t('common.resetDefault')}</button>
  </div>
</div>

<style>
  .row { margin-top: 14px; }
  .row:first-of-type { margin-top: 0; }
  .label { font-size: 13px; font-weight: 600; margin-bottom: 8px; }
  .swatches { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .swatch { width: 36px; height: 36px; border-radius: 50%; display: grid; place-items: center; box-shadow: inset 0 0 0 1px rgba(128, 128, 128, 0.35); }
  .swatch.saved { border-radius: 8px; }
  .swatch:hover { transform: scale(1.08); }
  .swatch.on { box-shadow: 0 0 0 2px var(--surface-2), 0 0 0 4px var(--text); }
  .custom { position: relative; display: inline-flex; align-items: center; gap: 8px; height: 36px; padding: 0 14px 0 8px; border-radius: 18px; background: var(--hover-tint); cursor: pointer; }
  .custom.on { box-shadow: 0 0 0 2px var(--text); }
  .custom .chip { width: 22px; height: 22px; border-radius: 50%; box-shadow: inset 0 0 0 1px rgba(128, 128, 128, 0.4); }
  .custom input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
  .save { height: 36px; padding: 0 12px; border-radius: 8px; color: var(--accent-fg); font-weight: 600; }
  .save:hover { background: var(--hover-tint); }
  .reset { height: 36px; padding: 0 12px; border-radius: 8px; color: var(--text-dim); }
  .reset:hover:not(:disabled) { background: var(--hover-tint); color: var(--text); }
  .reset:disabled { opacity: 0.4; cursor: default; }
</style>
