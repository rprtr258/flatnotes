package internal

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"

	"github.com/rprtr258/fun/set"
	"golang.org/x/sys/unix"
)

// Drain inotify synchronously so a query following an external write
// doesn't race a background event reader.
type inotifyWatch struct {
	file *os.File
	dirs map[int]string
	buf  [16384]byte
}

func newWatch() directoryWatch {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil
	}
	return &inotifyWatch{file: os.NewFile(uintptr(fd), "inotify"), dirs: make(map[int]string)}
}

func (w *inotifyWatch) close() { _ = w.file.Close() }

func (w *inotifyWatch) add(path string) {
	if w.dirs == nil {
		return
	}
	const mask = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_ATTRIB | unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_MOVE_SELF | unix.IN_DELETE_SELF | unix.IN_ONLYDIR | unix.IN_DONT_FOLLOW
	wd, err := unix.InotifyAddWatch(int(w.file.Fd()), path, mask)
	if err != nil {
		w.dirs = nil
		return
	}
	w.dirs[wd] = path
}

func (w *inotifyWatch) changes(root string) (set.Set[string], bool) {
	if w.dirs == nil {
		return set.Set[string]{}, false
	}
	dirty := set.New[string](0)
	// Bound work under continuous writes. Directory moves, lost watches
	// and queue overflow all require rebuilding the recursive watch set.
	for range 64 {
		n, err := unix.Read(int(w.file.Fd()), w.buf[:])
		if err == unix.EAGAIN {
			return dirty, true
		}
		if err != nil || n == 0 {
			return set.Set[string]{}, false
		}
		for data := w.buf[:n]; len(data) > 0; {
			wd := int(binary.NativeEndian.Uint32(data))
			mask := binary.NativeEndian.Uint32(data[4:])
			size := int(binary.NativeEndian.Uint32(data[12:]))
			dir, ok := w.dirs[wd]
			if !ok || size == 0 || mask&unix.IN_ISDIR != 0 {
				return set.Set[string]{}, false
			}
			name := unix.ByteSliceToString(data[unix.SizeofInotifyEvent : unix.SizeofInotifyEvent+size])
			data = data[unix.SizeofInotifyEvent+size:]
			if !strings.HasSuffix(name, _markdownExt) {
				continue
			}
			rel, err := filepath.Rel(root, filepath.Join(dir, name))
			if err != nil {
				return set.Set[string]{}, false
			}
			title := strings.TrimSuffix(rel, _markdownExt)
			if isValidTitle(title) {
				dirty.Add(title)
			}
		}
	}
	return set.Set[string]{}, false
}
