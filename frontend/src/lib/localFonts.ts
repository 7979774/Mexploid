/**
 * この PC に実際にインストールされているフォント名を取得する(Local Font Access API)。
 * WebView2 が対応していない・利用者が許可しなかった場合は null を返す
 * (呼び出し側は、既定のプリセットだけで済ませること)。
 */
export async function listInstalledFontFamilies(): Promise<string[] | null> {
  const w = window as unknown as { queryLocalFonts?: () => Promise<{ family: string }[]> };
  if (typeof w.queryLocalFonts !== 'function') return null;
  try {
    const fonts = await w.queryLocalFonts();
    const families = [...new Set(fonts.map((f) => f.family))];
    if (families.length === 0) return null;
    families.sort((a, b) => a.localeCompare(b, 'ja'));
    return families;
  } catch {
    return null; // 許可されなかった・取得中に失敗した
  }
}
