package video

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindFFmpeg(t *testing.T) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	installDir := filepath.Join(root, "TermiCam Release")
	bundleDir := filepath.Join(installDir, "libexec", "termicam")
	pathDir := filepath.Join(root, "tools")
	for _, dir := range []string{bundleDir, pathDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", pathDir)

	bundled := filepath.Join(bundleDir, name)
	onPath := filepath.Join(pathDir, name)
	for _, path := range []string{bundled, onPath} {
		// #nosec G306 -- LookPath requires executable fixtures on Unix.
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}

	executable := filepath.Join(installDir, "termicam")
	if err := os.WriteFile(executable, nil, 0600); err != nil {
		t.Fatal(err)
	}

	if got, err := findFFmpeg(executable); err != nil || got != bundled {
		t.Fatalf("findFFmpeg with bundled FFmpeg = %q, %v; want %q", got, err, bundled)
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(pathDir, "termicam")
		if err := os.Symlink(executable, link); err != nil {
			t.Fatal(err)
		}
		if got, err := findFFmpeg(link); err != nil || got != bundled {
			t.Fatalf("findFFmpeg via symlink = %q, %v; want %q", got, err, bundled)
		}
	}
	if err := os.Remove(bundled); err != nil {
		t.Fatal(err)
	}
	if got, err := findFFmpeg(executable); err != nil || got != onPath {
		t.Fatalf("findFFmpeg with FFmpeg on PATH = %q, %v; want %q", got, err, onPath)
	}
	if err := os.Remove(onPath); err != nil {
		t.Fatal(err)
	}
	if got, err := findFFmpeg(executable); err == nil {
		t.Fatalf("findFFmpeg without FFmpeg = %q, nil; want an error", got)
	}
}
