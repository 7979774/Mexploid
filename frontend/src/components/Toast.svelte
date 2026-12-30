<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import type { Toast } from '../lib/state.svelte';

  let { toast, ondismiss }: { toast: Toast; ondismiss: () => void } = $props();
</script>

<div class="toast" class:error={toast.kind === 'error'} role="status" aria-live="polite">
  <span class="msg">{toast.text}</span>
  <button title={t('common.close')} aria-label={t('common.close')} onclick={ondismiss}>×</button>
</div>

<style>
  .toast {
    position: fixed;
    left: 20px;
    bottom: 64px;
    z-index: 70;
    display: flex;
    align-items: flex-start;
    gap: 12px;
    max-width: min(560px, calc(100vw - 40px));
    padding: 12px 14px 12px 16px;
    border-radius: 10px;
    background: var(--surface-3);
    box-shadow: 0 6px 24px rgba(0, 0, 0, 0.5);
    font-size: 13.5px;
    line-height: 1.5;
  }
  .toast.error { background: #5a2a35; }
  .msg { white-space: pre-wrap; word-break: break-all; user-select: text; }
  button { font-size: 20px; line-height: 1; color: var(--text-dim); }
  button:hover { color: var(--text); }
</style>
