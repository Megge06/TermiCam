# Third-party software

TermiCam is licensed under the GNU General Public License version 3. See [LICENSE](LICENSE).

TermiCam embeds the Go Mono font from [golang.org/x/image](https://pkg.go.dev/golang.org/x/image/font/gofont) to measure character shapes. The Go fonts are copyright Bigelow & Holmes Inc. and the Go Authors, and are released under a BSD-style license, see [the Go font license](https://go.googlesource.com/image/+/master/font/gofont/ttfs/README).

TermiCam release archives include the [FFmpeg](https://ffmpeg.org/) executable under the GNU Lesser General Public License version 2.1 or later. FFmpeg is copyright the FFmpeg developers and its contributors. TermiCam runs FFmpeg as a separate process.

FFmpeg is based in part on the work of the Independent JPEG Group. The bundled source archive contains the JPEG-derived files as provided by FFmpeg.

The `libexec/termicam` directory contains the FFmpeg license text, upstream notices, and the bundled build's version and configuration. Linux archives include the musl copyright notice. Windows archives include notices for the MinGW-w64 and LLVM runtime components.

The corresponding FFmpeg source is included in each TermiCam release archive at `libexec/termicam/ffmpeg-source.tar.gz`. It contains the upstream source tarball and the scripts and workflow used to build it.
