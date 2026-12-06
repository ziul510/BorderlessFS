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
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	path, err = filepath.Abs(path)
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
