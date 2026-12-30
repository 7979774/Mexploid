# Mexploid

A video library for Windows. It keeps track of what you have watched and resumes playback in MPC-BE.

[日本語](README.ja.md)

![Mexploid](docs/screenshot-en.png)

## Requirements

- Windows (WebView2 Runtime)
- [MPC-BE](https://sourceforge.net/projects/mpcbe/) with its Web Interface enabled (default port 13579)
- [ffmpeg](https://ffmpeg.org/) (optional: thumbnails, durations)

## Build

Requires Go, Node.js and the [Wails v2](https://wails.io/) CLI.

```
wails build
```

The app is `build\bin\Mexploid.exe`. Its data is stored in `Data\` next to the exe.

## License

MIT. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for bundled components.
