<script lang="ts">
  import { t } from '../lib/i18n.svelte';
  import type { MetaProgress, ScanState } from '../lib/types';

  let { scan, meta }: { scan: ScanState; meta: MetaProgress } = $props();
</script>

<!-- 画面下のバーの右端に出す、動作中の状態。何も動いていなければ、何も出さない。 -->
{#if scan.running}
  <span class="status">{scan.found > 0 ? t('status.scanningFound', { n: scan.found }) : t('status.scanning')}</span>
{:else if meta.running}
  <span class="status">{t('status.probing', { done: meta.done, total: meta.total })}</span>
{:else if meta.noFfprobe}
  <span class="status warn" title={t('status.noFfmpegHint')}>{t('status.noFfmpeg')}</span>
{/if}

<style>
  /* 1 行に収める。入りきらなければ省略記号(詳細は title で読める)。 */
  .status { font-size: 12px; opacity: 0.85; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .warn { opacity: 1; font-weight: 600; }
</style>
