package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// applyMode stages a byte-preserving change before replacing the destination
func applyMode(path string, target mode) error {
	if target <= unknown || target > borderless {
		return errors.New("invalid display mode")
	}
	// Resolve links so the user's selection keeps pointing at the same file
	path, err := resolveConfigPath(path)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	block, err := inspectVideo(raw)
	if err != nil {
		return err
	}
	// The file may have changed since the selector last read it
	if block.currentMode() == target {
		return nil
	}
	updated := block.setMode(raw, target)
	if bytes.Equal(raw, updated) {
		return nil
	}
	destination, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Open without truncating to catch a read-only file or a conflicting writer
	handle, err := windows.CreateFile(destination, windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return fmt.Errorf("cannot write UserCfg.opt: %w", err)
	}
	_ = windows.CloseHandle(handle)

	staged, err := os.CreateTemp(filepath.Dir(path), ".borderlessfs-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	_, writeErr := staged.Write(updated)
	syncErr := staged.Sync()
	closeErr := staged.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	// Compare again after staging to avoid overwriting edits made during the write
	latest, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, latest) {
		return errors.New("UserCfg.opt changed during the update. Try again")
	}
	source, err := windows.UTF16PtrFromString(staged.Name())
	if err != nil {
		return err
	}
	return windows.MoveFileEx(source, destination, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

// resolveConfigPath uses the Windows file handle to follow junctions and symlinks
func resolveConfigPath(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	const volumeNameDOS, volumeNameGUID = 0, 1
	volumeFormat := uint32(volumeNameDOS)
	buf := make([]uint16, windows.MAX_PATH)
	// Windows reports the required buffer size for longer paths
	for {
		n, err := windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &buf[0], uint32(len(buf)), volumeFormat)
		// A junction can lead to a volume with no drive letter
		if errors.Is(err, windows.ERROR_PATH_NOT_FOUND) && volumeFormat == volumeNameDOS {
			volumeFormat = volumeNameGUID
			continue
		}
		if err != nil {
			// Some drivers and SMB servers cannot return a normalized path by handle
			if fallback := resolveConfigPathFallback(path, file); fallback != "" {
				return fallback, nil
			}
			return "", &os.PathError{Op: "resolve", Path: path, Err: err}
		}
		if n < uint32(len(buf)) {
			// Keep the extended-length prefix Windows supplies for the replacement
			return windows.UTF16ToString(buf[:n]), nil
		}
		buf = make([]uint16, n)
	}
}

// resolveConfigPathFallback accepts the old resolver's path only for the opened file
func resolveConfigPathFallback(path string, file *os.File) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return ""
	}
	opened, err := file.Stat()
	if err != nil {
		return ""
	}
	// Lstat checks the replacement entry itself if a link was missed or changed
	candidate, err := os.Lstat(resolved)
	if err != nil || !os.SameFile(opened, candidate) {
		return ""
	}
	return resolved
}
