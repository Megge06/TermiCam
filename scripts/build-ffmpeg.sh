#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 2 ]]; then
    echo "Usage: bash scripts/build-ffmpeg.sh <linux|darwin|windows> <amd64|arm64>" >&2
    exit 2
fi

target_os=$1
target_arch=$2
case "$target_arch" in
    amd64) arch=x86_64 ;;
    arm64) arch=aarch64 ;;
    *) echo "Unsupported architecture: $target_arch" >&2; exit 2 ;;
esac

ffmpeg=ffmpeg
configure_flags=(
    --arch="$arch"
    --disable-autodetect --disable-network --disable-doc --disable-debug
    --disable-ffplay --disable-ffprobe --disable-gpl --disable-nonfree --disable-version3
    --disable-shared --enable-static
)
case "$target_os" in
    linux)
        input=v4l2
        configure_flags+=(--extra-ldflags=-static)
        ;;
    darwin)
        input=avfoundation
        configure_flags+=(--enable-avfoundation)
        export MACOSX_DEPLOYMENT_TARGET=12.0
        ;;
    windows)
        input=dshow
        ffmpeg=ffmpeg.exe
        configure_flags+=(--target-os=mingw32 --cc=clang --cxx=clang++ --ar=llvm-ar
            --nm=llvm-nm --ranlib=llvm-ranlib --strip=llvm-strip --windres=llvm-windres
            --extra-ldflags=-static)
        ;;
    *) echo "Unsupported operating system: $target_os" >&2; exit 2 ;;
esac

version=9.1
sha256=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433
source_archive="ffmpeg-$version.tar.xz"
project_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
bundle_dir="$project_dir/release-assets/ffmpeg/$target_os-$target_arch/libexec/termicam"
source_dir="$project_dir/release-assets/ffmpeg-source"
build_dir=$(mktemp -d)
trap 'rm -rf "$build_dir"' EXIT

cd "$build_dir"
if [[ -f "$source_dir/$source_archive" ]]; then
    cp "$source_dir/$source_archive" .
else
    curl --fail --silent --show-error --location --retry 3 \
        "https://ffmpeg.org/releases/$source_archive" --output "$source_archive"
fi
if command -v sha256sum >/dev/null; then
    printf '%s  %s\n' "$sha256" "$source_archive" | sha256sum -c -
else
    printf '%s  %s\n' "$sha256" "$source_archive" | shasum -a 256 -c -
fi
tar -xf "$source_archive"

cd "ffmpeg-$version"
if ! ./configure "${configure_flags[@]}" --enable-indev="$input"; then
    if [[ -f ffbuild/config.log ]]; then tail -n 100 ffbuild/config.log >&2; fi
    exit 1
fi
input_symbol=$(printf '%s' "$input" | tr '[:lower:]' '[:upper:]')
if ! grep -Fx "CONFIG_${input_symbol}_INDEV=yes" ffbuild/config.mak >/dev/null; then
    echo "FFmpeg configure did not enable the $input camera input." >&2
    exit 1
fi
make -j "$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)" "$ffmpeg"

echo "Checking FFmpeg camera input: $input"
if ! ./"$ffmpeg" -hide_banner -demuxers | grep -E "(^|[ ,])$input([ ,]|$)" >/dev/null; then
    echo "The built FFmpeg does not list the $input camera input." >&2
    exit 1
fi

echo "Checking FFmpeg license"
license_text=$(./"$ffmpeg" -hide_banner -L)
if [[ "$license_text" != *"GNU Lesser General Public"* || "$license_text" != *"version 2.1 of the License"* ]]; then
    printf 'Expected FFmpeg to report LGPL 2.1 or later. Got:\n%s\n' "$license_text" >&2
    exit 1
fi

echo "Checking FFmpeg RGB24 frame output"
./"$ffmpeg" -v error -f lavfi -i testsrc=size=32x32 -vf scale=16:16 \
    -frames:v 1 -pix_fmt rgb24 -f rawvideo "$build_dir/frame.rgb"
frame_bytes=$(wc -c < "$build_dir/frame.rgb")
if [[ "$frame_bytes" -ne 768 ]]; then
    echo "Expected a 768-byte RGB24 frame. Got $frame_bytes bytes." >&2
    exit 1
fi

mkdir -p "$bundle_dir" "$source_dir"
install -m 755 "$ffmpeg" "$bundle_dir/$ffmpeg"
install -m 644 COPYING.LGPLv2.1 "$bundle_dir/FFmpeg-COPYING.LGPLv2.1"
install -m 644 LICENSE.md "$bundle_dir/FFmpeg-LICENSE.md"
./"$ffmpeg" -version > "$bundle_dir/FFmpeg-build.txt"
if [[ "$target_os" == windows ]]; then
    runtime_licenses="${MINGW_PREFIX:?Run the Windows build from MSYS2 CLANG64 or CLANGARM64}/share/licenses"
    install -m 644 "$runtime_licenses/crt/COPYING.MinGW-w64-runtime.txt" "$bundle_dir/MinGW-w64-runtime.txt"
    install -m 644 "$runtime_licenses/compiler-rt/LICENSE" "$bundle_dir/Compiler-RT-LICENSE.txt"
    install -m 644 "$runtime_licenses/libc++/LICENSE" "$bundle_dir/Libcxx-LICENSE.txt"
    install -m 644 "$runtime_licenses/libunwind/LICENSE" "$bundle_dir/Libunwind-LICENSE.txt"
    install -m 644 "$runtime_licenses/winpthreads/COPYING" "$bundle_dir/Winpthreads-COPYING.txt"
fi
cp "$build_dir/$source_archive" "$source_dir/"
