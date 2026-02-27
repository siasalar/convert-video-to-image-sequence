# FrameForge

A fast, cross-platform web application for converting video files to image sequences (JPG, WebP) or animated GIFs. Built with Go and FFmpeg.

![License](https://img.shields.io/badge/license-MIT-blue.svg)

## Features

- **Multiple output formats** – Export as JPG, WebP image sequences or animated GIF
- **Visual frame range selector** – Drag handles on a thumbnail timeline to pick start/end frames
- **Quality control** – Adjustable quality slider (1–100%) for all formats
- **FPS control** – Extract at any frame rate with quick presets (1, 10, 24, 30, 60, original)
- **Resolution scaling** – Resize output with custom width/height
- **File browser** – Built-in server-side file browser to select input video and output directory
- **Drag & drop** – Drop video files directly into the browser window
- **Live progress** – Real-time progress bar with frame counter during conversion
- **Cross-platform** – Works on Windows, macOS, and Linux
- **Auto-setup** – `make run` automatically installs Go and FFmpeg if missing
- **Zero runtime dependencies** – Single Go binary with embedded web UI

## Quick Start

```bash
git clone https://github.com/siasalar/convert-video-to-image-sequence.git
cd convert-video-to-image-sequence
make run
```

That's it. The setup script automatically detects your OS and installs any missing dependencies (Go, FFmpeg) using your system's package manager, then builds and launches the app.

### What gets installed automatically

| Dependency | Windows | macOS | Linux |
|------------|---------|-------|-------|
| **Go 1.22+** | `winget` / `choco` | `brew` | `apt` / `dnf` / `pacman` / `apk` / `zypper` |
| **FFmpeg** | `winget` / `choco` | `brew` | `apt` / `dnf` (+ RPM Fusion) / `pacman` / `apk` / `zypper` |

### Prerequisites

You only need **Make** and a supported package manager:

| OS | Make | Package Manager |
|----|------|-----------------|
| **macOS** | Pre-installed (Xcode CLI Tools) | [Homebrew](https://brew.sh) |
| **Linux** | Pre-installed | `apt`, `dnf`, `pacman`, `apk`, or `zypper` |
| **Windows** | Install via `choco install make` or use Git Bash | `winget` (built-in) or [Chocolatey](https://chocolatey.org/) |

### Windows without Make

If you're on Windows and don't have `make` or Git Bash, use the included batch files:

```cmd
run.bat
```

### Without Make (manual)

If you already have Go and FFmpeg installed:

```bash
go build -o frameforge .
./frameforge        # Linux/macOS
.\frameforge.exe    # Windows
```

## Usage

1. **Load a video** – Drag & drop a file, upload, or browse your filesystem
2. **Preview** – Watch the video in the built-in player
3. **Select frame range** – Drag the timeline handles or type exact frame numbers
4. **Configure output** – Choose format (JPG/WebP/GIF), quality, FPS, and resolution
5. **Set export path** – Pick an output directory with the file browser
6. **Convert** – Click "Start Conversion" and watch the progress bar

## Supported Video Formats

MP4, AVI, MKV, MOV, WMV, FLV, WebM, M4V, MPG, MPEG, 3GP, TS, MTS, VOB, OGV — and any other format supported by your FFmpeg installation.

## Project Structure

```
├── main.go                    # Entry point, embedded web server
├── internal/
│   ├── model/model.go         # Data structures
│   ├── ffmpeg/ffmpeg.go       # FFmpeg wrapper (probe, thumbnails, convert)
│   └── handler/handler.go     # HTTP API handlers
├── web/
│   ├── index.html             # Single-page UI
│   ├── css/style.css          # Styling
│   └── js/app.js              # Frontend logic
├── scripts/
│   └── setup.sh               # Auto-install dependencies (Go, FFmpeg)
├── Makefile                   # Build and run commands
├── LICENSE                    # MIT
└── README.md
```

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/upload` | Upload a video file |
| `POST` | `/api/video/load` | Load video from local path |
| `GET`  | `/api/video/info` | Get current video metadata |
| `GET`  | `/api/video/stream` | Stream video for playback |
| `POST` | `/api/convert` | Start conversion (SSE progress) |
| `POST` | `/api/convert/cancel` | Cancel active conversion |
| `GET`  | `/api/browse` | Browse filesystem directories |
| `GET`  | `/api/browse/roots` | Get filesystem roots |
| `POST` | `/api/open-dir` | Open directory in file manager |

## Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/my-feature`)
3. Commit your changes (`git commit -m 'Add my feature'`)
4. Push to the branch (`git push origin feature/my-feature`)
5. Open a Pull Request

## License

[MIT](LICENSE)
