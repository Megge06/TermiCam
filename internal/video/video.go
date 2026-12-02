package video

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Device identifies a camera as exposed by the host platform.

type Device struct {
	ID   string
	Name string
}

func (d Device) String() string {
	if d.Name == "" || d.Name == d.ID {
		return d.ID
	}

	return fmt.Sprintf("%s (%s)", d.Name, d.ID)
}

// Session manages the lifecycle of the background FFmpeg capture process.
type Session struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	stderr *stderrBuffer
	cancel context.CancelFunc
	width  int
	height int
}

type stderrBuffer struct {
	mu    sync.Mutex
	data  []byte
	limit int
}

func newStderrBuffer(limit int) *stderrBuffer {
	return &stderrBuffer{limit: limit}
}

func (b *stderrBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.limit <= 0 {
		return len(p), nil
	}
	if len(p) >= b.limit {
		b.data = append(b.data[:0], p[len(p)-b.limit:]...)
		return len(p), nil
	}

	b.data = append(b.data, p...)
	if overflow := len(b.data) - b.limit; overflow > 0 {
		copy(b.data, b.data[overflow:])
		b.data = b.data[:b.limit]
	}

	return len(p), nil
}

func (b *stderrBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return strings.TrimSpace(string(b.data))
}

func ffmpegPath() (string, error) {
	executable, _ := os.Executable()
	return findFFmpeg(executable)
}

func findFFmpeg(executable string) (string, error) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	if executable != "" {
		if resolved, err := filepath.EvalSymlinks(executable); err == nil {
			executable = resolved
		}
		bundled := filepath.Join(filepath.Dir(executable), "libexec", "termicam", name)
		if path, err := exec.LookPath(bundled); err == nil {
			return path, nil
		}
	}

	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("FFmpeg unavailable: keep the bundled libexec directory beside TermiCam or install FFmpeg on PATH: %w", err)
	}
	return path, nil
}

func newSession(width, height int, args []string) (*Session, error) {
	path, err := ffmpegPath()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())

	// #nosec G204 -- The executable comes from the release directory or PATH, and arguments are constructed by the platform backend.
	cmd := exec.CommandContext(ctx, path, args...)
	stderr := newStderrBuffer(8192)
	cmd.Stderr = stderr

	stdout, err := cmd.StdoutPipe()

	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create ffmpeg stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start ffmpeg subprocess: %w", err)
	}

	return &Session{
		cmd:    cmd,
		stdout: stdout,
		stderr: stderr,
		cancel: cancel,
		width:  width,
		height: height,
	}, nil
}

// ReadFrame reads a single frame of video data into the buffer
func (s *Session) ReadFrame(dest []byte) error {
	expectedSize := s.width * s.height * 3
	if len(dest) < expectedSize {
		return fmt.Errorf("destination buffer too small: got %d bytes, need at least %d", len(dest), expectedSize)
	}

	_, err := io.ReadFull(s.stdout, dest[:expectedSize])
	if err == nil {
		return nil
	}

	if stderr := s.stderr.String(); stderr != "" {
		return fmt.Errorf("failed to read ffmpeg frame: %w: %s", err, stderr)
	}

	return err
}

// Close gracefully cancels the execution
func (s *Session) Close() error {
	s.cancel()

	// Wait for the process to exit to prevent zombie child processes
	_ = s.cmd.Wait()

	return s.stdout.Close()
}
