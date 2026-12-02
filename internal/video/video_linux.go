//go:build linux

package video

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

var videoDeviceRegex = regexp.MustCompile(`^/dev/video\d+$`)

const (
	v4l2Capture       = 1
	v4l2Output        = 2
	v4l2CaptureMPlane = 9
	v4l2OutputMPlane  = 10
)

// These structures match the Linux V4L2 userspace ABI in linux/videodev2.h.
type v4l2Capability struct {
	driver     [16]byte
	card       [32]byte
	busInfo    [32]byte
	version    uint32
	caps       uint32
	deviceCaps uint32
	reserved   [3]uint32
}

type v4l2Format struct {
	kind uint32
	// The 200-byte union contains pointers, so its alignment depends on the ABI.
	_         [0]uintptr
	width     uint32
	height    uint32
	remaining [192]byte
}

func ListDevices() ([]Device, error) {
	entries, err := os.ReadDir("/dev")
	if err != nil {
		return nil, err
	}

	var devices []Device
	var permissionErr error
	for _, entry := range entries {
		path := "/dev/" + entry.Name()
		if !videoDeviceRegex.MatchString(path) {
			continue
		}

		device, err := queryV4L2Device(path)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				permissionErr = err
			}
			continue
		}
		devices = append(devices, device)
	}
	if len(devices) == 0 && permissionErr != nil {
		return nil, permissionErr
	}
	return devices, nil
}

func queryV4L2Device(path string) (Device, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return Device{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = unix.Close(fd) }()

	var caps v4l2Capability
	// Linux uses different ioctl direction bits on MIPS and PowerPC.
	read := uintptr(0x80000000)
	switch runtime.GOARCH {
	case "mips", "mipsle", "mips64", "mips64le", "ppc64", "ppc64le":
		read = 0x40000000
	}
	request := read | unsafe.Sizeof(caps)<<16 | 'V'<<8
	// #nosec G103 -- The kernel writes the V4L2 capability structure to this pointer.
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(unsafe.Pointer(&caps))); errno != 0 {
		return Device{}, fmt.Errorf("query V4L2 capabilities for %s: %w", path, errno)
	}

	name, _, _ := bytes.Cut(caps.card[:], []byte{0})
	return Device{ID: path, Name: string(name)}, nil
}

func GetDeviceResolution(device Device) (int, int, error) {
	if !videoDeviceRegex.MatchString(device.ID) {
		return 640, 480, fmt.Errorf("unsafe device path rejected: %q", device.ID)
	}

	fd, err := unix.Open(device.ID, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return 640, 480, fmt.Errorf("open %s: %w", device.ID, err)
	}
	defer func() { _ = unix.Close(fd) }()

	var lastErr error
	for _, kind := range []uint32{v4l2Capture, v4l2CaptureMPlane, v4l2Output, v4l2OutputMPlane} {
		format := v4l2Format{kind: kind}
		request := 0xc0000000 | unsafe.Sizeof(format)<<16 | 'V'<<8 | 4
		// #nosec G103 -- The kernel reads and updates the V4L2 format structure at this pointer.
		if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(unsafe.Pointer(&format))); errno != 0 {
			lastErr = errno
			continue
		}
		if format.width > 0 && format.height > 0 {
			// #nosec G115 -- Camera dimensions returned by the kernel fit in an int.
			return int(format.width), int(format.height), nil
		}
		lastErr = errors.New("empty dimensions")
	}
	return 640, 480, fmt.Errorf("query V4L2 resolution for %s: %w", device.ID, lastErr)
}

func GetDeviceFramerate(device Device, _, _, _ int) (float64, error) {
	if !videoDeviceRegex.MatchString(device.ID) {
		return 0, fmt.Errorf("unsafe device path rejected: %q", device.ID)
	}

	return 0, nil
}

func NewSession(device Device, _, _, width, height, fps int, _ float64) (*Session, error) {
	if !videoDeviceRegex.MatchString(device.ID) {
		return nil, fmt.Errorf("unsafe device path rejected: %q", device.ID)
	}

	args := []string{
		"-nostdin",
		"-f", "v4l2",
		"-i", device.ID,
		"-vf", fmt.Sprintf("scale=%d:%d", width, height),
		"-r", fmt.Sprintf("%d", fps),
		"-f", "rawvideo",
		"-pix_fmt", "rgb24",
		"-",
	}

	return newSession(width, height, args)
}
