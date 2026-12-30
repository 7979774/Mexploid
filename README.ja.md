# Mexploid

Windows 用の動画ライブラリ。視聴状態を記録し、MPC-BE で続きから再生します。

[English](README.md)

![Mexploid](docs/screenshot-ja.png)

## 必要なもの

- Windows(WebView2 ランタイム)
- [MPC-BE](https://sourceforge.net/projects/mpcbe/)(Web Interface を有効にする。既定のポートは 13579)
- [ffmpeg](https://ffmpeg.org/)(任意。サムネイル・長さの取得)

## ビルド

Go、Node.js、[Wails v2](https://wails.io/) の CLI が必要です。

```
wails build
```

`build\bin\Mexploid.exe` ができます。データは exe と同じフォルダの `Data\` に保存されます。

## ライセンス

MIT。同梱しているものの許諾は [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) にあります。
