# THIRD_PARTY_NOTICES.md を作り直す。依存を更新したら、wails build のあとに実行する(build\bin\Mexploid.exe に入った Go モジュールを読む)。
# 使い方: pwsh scripts/gen-notices.ps1
param([string]$Root = (Split-Path $PSScriptRoot -Parent))
Set-Location $Root
$cache = go env GOMODCACHE
function Esc($p) { ($p -creplace '([A-Z])', { '!' + $_.Groups[1].Value.ToLower() }) }
$deps = go version -m build\bin\Mexploid.exe | Select-String '^\s+dep\s+(\S+)\s+(\S+)' |
  ForEach-Object { [pscustomobject]@{ Name = $_.Matches[0].Groups[1].Value; Ver = $_.Matches[0].Groups[2].Value; Dir = $null } }
foreach ($d in $deps) { $d.Dir = Join-Path $cache ((Esc $d.Name) + '@' + $d.Ver) }
$svelteVer = (Get-Content frontend\node_modules\svelte\package.json -Raw | ConvertFrom-Json).version
$goVer = (go env GOVERSION)
$all = @([pscustomobject]@{ Name = 'Go standard library'; Ver = $goVer; Dir = (go env GOROOT) }) + @($deps) + [pscustomobject]@{ Name = 'svelte (npm)'; Ver = $svelteVer; Dir = (Resolve-Path frontend\node_modules\svelte).Path }

$sb = [System.Text.StringBuilder]::new()
[void]$sb.AppendLine('# Third-party notices')
[void]$sb.AppendLine()
[void]$sb.AppendLine('Mexploid includes the following third-party software. Each component is distributed under the license reproduced below.')
[void]$sb.AppendLine()
foreach ($d in $all) {
  # LICENSE のほか、LICENSE-SQLITE・LICENSE-3RD-PARTY.md など、同梱されたコードの許諾も含める(ロゴ画像の許諾は除く)
  $lics = @(Get-ChildItem $d.Dir -File | Where-Object { $_.Name -match '^(LICEN[CS]E|COPYING)' -and $_.Name -notmatch 'LOGO' } | Sort-Object { $_.Name.Length }, Name)
  if ($lics.Count -eq 0) { throw "license not found: $($d.Name)" }
  [void]$sb.AppendLine("## $($d.Name) $($d.Ver)")
  [void]$sb.AppendLine()
  foreach ($lic in $lics) {
    if ($lics.Count -gt 1) { [void]$sb.AppendLine("$($lic.Name):"); [void]$sb.AppendLine() }
    $text = (Get-Content $lic.FullName -Raw -Encoding UTF8).TrimEnd()
    [void]$sb.AppendLine('````')
    [void]$sb.AppendLine($text)
    [void]$sb.AppendLine('````')
    [void]$sb.AppendLine()
  }
}
# 画面のアイコン(frontend/src/components/Icon.svelte)は、Google の Material Icons のパスを使っている。
# 許諾の本文は、手を加えていない Apache-2.0 の全文(TypeScript に同梱のもの)を使う。
$apache = (Get-Content frontend\node_modules\typescript\LICENSE.txt -Raw -Encoding UTF8).TrimEnd()
if ($apache -notmatch '^Apache License') { throw 'Apache-2.0 text not found' }
[void]$sb.AppendLine('## Material Icons (Google)')
[void]$sb.AppendLine()
[void]$sb.AppendLine('The icon paths in `frontend/src/components/Icon.svelte` are from Material Icons (https://github.com/google/material-design-icons), Copyright Google LLC, licensed under the Apache License, Version 2.0:')
[void]$sb.AppendLine()
[void]$sb.AppendLine('````')
[void]$sb.AppendLine($apache)
[void]$sb.AppendLine('````')
[System.IO.File]::WriteAllText((Join-Path $Root 'THIRD_PARTY_NOTICES.md'), $sb.ToString().TrimEnd() + "`n", [System.Text.UTF8Encoding]::new($false))
"wrote $($all.Count) components"
