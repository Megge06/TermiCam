<img width="523" height="132" alt="TermiCam Ascii Art" src="https://github.com/user-attachments/assets/f97967de-3e74-4d5d-aea6-7d36c93c4d7c" />

# TermiCam

<p align="left">
  <a href="https://github.com/Megge06/TermiCam/releases">
    <img src="https://img.shields.io/github/v/release/Megge06/TermiCam?color=a4326b&label=release" alt="Latest Release">
  </a>
  <a href="https://github.com/Megge06/TermiCam/blob/main/LICENSE">
    <img src="https://img.shields.io/badge/license-GPLv3-a4326b" alt="License GPLv3">
  </a>
  <img src="https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white" alt="Go Version">
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-00f5d4?logo=gnubash&logoColor=black" alt="Platforms Supported">
  <img src="https://img.shields.io/badge/releases-FFmpeg%20Included-FF007F?logo=ffmpeg&logoColor=white" alt="FFmpeg Included in Releases">
  </a>
</p>

A real-time ASCII camera for your terminal.

TermiCam is a Go TUI application that reads camera frames through FFmpeg and renders them as ASCII art in your terminal. It supports Linux, macOS, and Windows camera capture through platform-specific FFmpeg backends.

TermiCam supports both real and virtual camera inputs, as well as lightweight session recording and playback.

<img width="600" height="377" alt="Demonstration GIF" src="https://github.com/user-attachments/assets/d0660ea8-4ce9-4a10-ad69-5e6ef702bbc4" />

---

## Requirements

- A terminal with enough space to render the camera view.
- **Go** to build the app from source.
- **FFmpeg** on your `PATH` for live capture from a source build or `go install`. The GitHub release archives include FFmpeg.

Platform-specific requirements:

- **Linux:** the user running TermiCam needs access to the camera's `/dev/video*` device.
- **macOS:** grant camera permission to the terminal app you use to run TermiCam.
- **Windows:** use an FFmpeg build with DirectShow support. Most common Windows FFmpeg builds include this.

---

## Installation

### Pre-compiled Binaries (Recommended)

If you do not have Go installed, you can download a pre-compiled binary for your operating system and architecture directly from the [GitHub Releases](https://github.com/Megge06/TermiCam/releases) page.

Keep the extracted `libexec` directory alongside `termicam` or `termicam.exe`. TermiCam uses the bundled FFmpeg first and falls back to one on `PATH`. See [third-party notices](NOTICE.md) for the FFmpeg license and corresponding source.

#### Linux & macOS

1. Download the archive for your system (e.g., `termicam_Darwin_x86_64.tar.gz` or `termicam_Linux_arm64.tar.gz`).
2. Extract the archive and run TermiCam.

   ```sh
   mkdir -p termicam-release
   tar -xzf termicam_*.tar.gz -C termicam-release
   ./termicam-release/termicam
   ```

3. Optionally add a symlink to a directory on your `PATH`.
   ```sh
   mkdir -p "$HOME/.local/bin"
   ln -s "$PWD/termicam-release/termicam" "$HOME/.local/bin/termicam"
   ```

> [!TIP]
> **macOS Users:** Because the binary is not signed/notarized by Apple, you may see a "Developer Cannot Be Verified" warning on the first run. To allow execution, you can run:
> `xattr -dr com.apple.quarantine termicam-release`

#### Windows

1. Download the `.zip` archive for your architecture (e.g., `termicam_Windows_x86_64.zip`).
2. Extract the folder.
3. Run `.\termicam.exe` from PowerShell or Command Prompt in the extracted folder. To run it from elsewhere, add the folder to your `PATH`.

### Via Go

If you have Go installed on your machine, you can install TermiCam directly to your `$GOPATH/bin`:

```sh
go install github.com/Megge06/TermiCam/cmd/termicam@latest
```

---

## Local Setup

Clone the repository:

```sh
git clone https://github.com/Megge06/TermiCam.git
cd TermiCam
```

Install Go dependencies:

```sh
go mod download
```

Run the app from source:

```sh
go run ./cmd/termicam
```

Build a local binary:

```sh
go build -o termicam ./cmd/termicam
```

Run the built binary on Linux or macOS:

```sh
./termicam
```

On Windows, build and run from PowerShell:

```powershell
go build -o termicam.exe ./cmd/termicam
.\termicam.exe
```

---

## Installing FFmpeg for Source Builds

### macOS

Install FFmpeg:

```sh
brew install ffmpeg
```

When you first run TermiCam, macOS may ask for camera access. Allow access for the terminal application you are using, such as Terminal, iTerm2, or VS Code.

If camera access was previously denied, update it in **System Settings > Privacy & Security > Camera**.

### Linux

Install FFmpeg.

Debian or Ubuntu:

```sh
sudo apt update
sudo apt install ffmpeg
```

Fedora:

```sh
sudo dnf install ffmpeg
```

Arch Linux:

```sh
sudo pacman -S ffmpeg
```

### Windows

Install Go and FFmpeg with `winget` from PowerShell:

```powershell
winget install --id GoLang.Go -e
winget install --id Gyan.FFmpeg -e
```

Restart PowerShell after installation so the updated `PATH` is loaded.

Confirm FFmpeg is available:

```powershell
ffmpeg -version
```

Confirm DirectShow can see video devices:

```powershell
ffmpeg -hide_banner -f dshow -list_devices true -i dummy
```

TermiCam uses FFmpeg's DirectShow input on Windows. If no camera appears, check Windows camera privacy settings and make sure desktop apps are allowed to access the camera.

---

## Usage

### Live Mode

Start the app:

```sh
go run ./cmd/termicam
```

The app starts on a settings screen. Configure display options, proceed to device selection, choose a camera, and press Enter to start the ASCII camera view.

- **Render Mode:** how characters are picked.
  - **Shape** (default) picks the character whose shape best matches each cell.
  - **Edges** draws `| / - \` along outlines on top of the brightness ramp.
  - **Classic** maps brightness to the palette ramp.
  - **Half-block** draws two color pixels per cell with `▀`.
- **Color Style:** Off, Foreground (true cell color), Vivid (cell hue at a raised lightness), or Background (colored cell behind a lighter character). Colors are reduced automatically on terminals without true-color support.
- **Palette Mode:** Default, Detailed, or Custom. Characters are ordered by how much ink they have, so a custom palette can be typed in any order.
- **Dithering:** spreads brightness error to neighbouring cells for smoother gradients.
- **Mirror Image**, **Target FPS** and **Character Aspect Ratio**.

### Playback Mode

You can play back previously recorded `.tcam` video sessions directly from the command line:

```sh
go run ./cmd/termicam path/to/recording.tcam
```

This launches TermiCam directly in a lightweight streaming viewer that loops the file infinitely. Press **Esc** or **q** to close the program.

---

## Using as a Virtual Camera (OBS Studio)

If you want to use your live ASCII feed as a system webcam for video calls or other things, you can easily route TermiCam's output through **OBS Studio** without installing custom virtual camera drivers:

1. **Start TermiCam:** Run the application in your preferred terminal emulator.
2. **Open OBS Studio:** Download and launch [OBS Studio](https://obsproject.com/).
3. **Add a Capture Source:** Under the **Sources** panel, click the `+` button and add Window Capture.
4. **Select your Terminal:** Configure the source to target your open terminal window running TermiCam.
5. **Crop the Window Borders:** Adjust the size of the window in the preview to fill it completely with the output from TermiCam.
6. **Start the Virtual Camera:** Click **Start Virtual Camera** under the _Controls_ panel in the bottom-right of OBS.
7. **Select OBS as your Input:** In your video application, change your input device to **OBS Virtual Camera**.

---

## Keyboard Shortcuts

### Settings Screen

- **Up / Down (`j` / `k`):** Move between configuration items.
- **Space / Left / Right:** Toggle settings.
- **Enter:** Save settings and proceed to device selection (or confirm active input editing).
- **Esc (while editing):** Cancel text input editing and restore previous value.

### Device Selection

- **Up / Down:** Navigate the list of detected video devices.
- **`/`:** Enter search mode to filter devices by name or path.
- **Space:** Check/uncheck a device.
- **Enter:** Connect to the selected/checked device and start the camera stream.
- **Esc / Backspace:** Return to the Settings screen.

### Camera View

- **`h`:** Toggle the HUD sidebar on and off for a minimal, full-screen ASCII display.
- **`r`:** Toggle recording on/off (only available in live mode).
- **Esc / Backspace:** Stop the active session and return to the Device Selection screen (or exit immediately if in Playback Mode).
- **`q` / Ctrl+C:** Terminate the application immediately.

---

## Development Commands

Run all Go tests from the repository root.

```sh
go test ./...
```

Run just the FFmpeg discovery test. It checks bundled FFmpeg discovery and the fallback to `PATH` using temporary files.

```sh
go test -v ./internal/video -run '^TestFindFFmpeg$'
```

Run linting:

```sh
golangci-lint run
```

Format Go files:

```sh
gofmt -w .
```

Build for the current platform:

```sh
go build -o termicam ./cmd/termicam
```

To test the release layout across all six targets, run the **Release** workflow manually in GitHub Actions. Its `termicam-release-snapshot` artifact contains the six release archives and `checksums.txt`.

---

## Troubleshooting

### `ffmpeg` Not Found

For a GitHub release, check that the extracted `libexec/termicam` directory is next to the executable. For a source build, check that FFmpeg is available on your `PATH`.

```sh
ffmpeg -version
```

### No Camera Devices Found

Check that your operating system can see the camera first.

Linux:

```sh
ls -l /dev/video*
```

macOS:

```sh
ffmpeg -hide_banner -f avfoundation -list_devices true -i ""
```

Windows:

```powershell
ffmpeg -hide_banner -f dshow -list_devices true -i dummy
```

### Permission Errors

- **macOS:** allow camera access for your terminal in System Settings.
- **Windows:** allow camera access for desktop apps in Camera privacy settings.
- **Linux:** make sure your user has permission to access `/dev/video*` devices.

### Slow Rendering

Try lowering the target FPS in the settings screen or use a smaller terminal window. TermiCam caps capture scaling to reduce CPU load, but color output and detailed/custom palettes can still be heavier in large terminals.

---

## Project Structure

- `cmd/termicam/main.go`: application entry point.
- `internal/tui/`: Bubble Tea model, update loop, views, and styling.
- `internal/video/`: platform-specific camera discovery and FFmpeg capture sessions.
- `internal/ascii/`: RGB24 frame to ASCII conversion.

---

## Built With

- **[Bubble Tea](https://github.com/charmbracelet/wbubbletea)** - A powerful little TUI framework, used to power TermiCam's interface.
- **[Lip Gloss](https://github.com/charmbracelet/lipgloss)** - Style definitions for nice terminal layouts, used for styling and rendering in the TUI.
- **[FFmpeg](https://github.com/ffmpeg/ffmpeg)** - A complete, cross-platform solution to record, convert and stream audio and video, used for getting a stream of the camera video.

## Acknowledgments

- **Algorithm Inspiration:** The core image-to-ASCII conversion logic, character mapping, and 8-bit color scaling in this project were heavily inspired by the fantastic [ascii-image-converter](https://github.com/TheZoraiz/ascii-image-converter) by [Zoraiz Hassan](https://github.com/TheZoraiz).
- **Shape matching** follows Alex Harri's [ASCII characters are not pixels](https://alexharri.com/blog/ascii-rendering), edge characters follow Acerola's edge-detection ASCII shader, and the half-block mode is inspired by [Chafa](https://github.com/hpjansson/chafa).
