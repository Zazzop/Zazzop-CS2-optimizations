//go:build windows

package win

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func diskFree(root string) (free, total uint64, err error) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, 0, err
	}
	var avail, tot, totFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &tot, &totFree); err != nil {
		return 0, 0, err
	}
	return avail, tot, nil
}

// isReparse reports whether path is a reparse point (symlink, junction,
// mount point, cloud placeholder ...). Errors count as "yes" (fail safe).
func isReparse(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	a, err := windows.GetFileAttributes(p)
	if err != nil {
		return true
	}
	return a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// oemToString decodes console output of programs that write the system's OEM
// code page (857 on a Turkish system, 437 or 850 elsewhere).
func oemToString(b []byte) string {
	const cpOEM = 1
	if len(b) == 0 {
		return ""
	}
	n, err := windows.MultiByteToWideChar(cpOEM, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return strings.ToValidUTF8(string(b), "?")
	}
	w := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(cpOEM, 0, &b[0], int32(len(b)), &w[0], n); err != nil {
		return strings.ToValidUTF8(string(b), "?")
	}
	return windows.UTF16ToString(w)
}

// finalPath returns where an open handle really points, after every link in
// its path was resolved by the file system.
func finalPath(f *os.File) (string, error) {
	buf := make([]uint16, 32768)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(windows.UTF16ToString(buf[:n]), `\\?\`), nil
}

// longPath expands 8.3 names ("USERNA~1"); on failure the input is returned.
func longPath(p string) string {
	in, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, 32768)
	n, err := windows.GetLongPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		return p
	}
	return windows.UTF16ToString(buf[:n])
}
