package serve

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"telah3/internal/core"
)

const (
	ioReparseTagMountPoint   = 0xA0000003
	fsctlSetReparsePoint     = 0x000900A4
	fileFlagOpenReparsePoint = 0x00200000
)

var procDeviceIoControl = syscall.NewLazyDLL("kernel32.dll").NewProc("DeviceIoControl")

// createDirectoryJunction creates an NTFS directory junction at linkPath (which
// must be an empty, existing directory) pointing to targetAbs. Unlike symlinks,
// junctions need no administrator privileges and work across drives (C: -> D:),
// without copying a single byte of model weights.
func createDirectoryJunction(linkPath, targetAbs string) error {
	targetAbs = filepath.Clean(targetAbs)
	printName := strings.ReplaceAll(targetAbs, "/", `\`)
	var substName string
	if strings.HasPrefix(printName, `\\`) {
		substName = `\??\UNC\` + strings.TrimPrefix(printName, `\\`)
	} else {
		substName = `\??\` + printName
	}
	subU16, err := syscall.UTF16FromString(substName)
	if err != nil {
		return err
	}
	priU16, err := syscall.UTF16FromString(printName)
	if err != nil {
		return err
	}
	subBytes := len(subU16) * 2
	priBytes := len(priU16) * 2
	// REPARSE_DATA_BUFFER: 8-byte header + 8-byte MountPointReparseBuffer fields
	// + PathBuffer (SubstituteName + NUL + PrintName + NUL).
	buf := make([]byte, 16+subBytes+priBytes)
	binary.LittleEndian.PutUint32(buf[0:4], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:6], uint16(8+subBytes+priBytes))
	binary.LittleEndian.PutUint16(buf[6:8], 0)
	binary.LittleEndian.PutUint16(buf[8:10], 0)                   // SubstituteNameOffset
	binary.LittleEndian.PutUint16(buf[10:12], uint16(subBytes-2)) // SubstituteNameLength
	binary.LittleEndian.PutUint16(buf[12:14], uint16(subBytes))   // PrintNameOffset
	binary.LittleEndian.PutUint16(buf[14:16], uint16(priBytes-2)) // PrintNameLength
	for i, u := range subU16 {
		binary.LittleEndian.PutUint16(buf[16+i*2:], u)
	}
	priStart := 16 + subBytes
	for i, u := range priU16 {
		binary.LittleEndian.PutUint16(buf[priStart+i*2:], u)
	}

	lp, err := syscall.UTF16PtrFromString(linkPath)
	if err != nil {
		return err
	}
	h, err := syscall.CreateFile(lp, syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|fileFlagOpenReparsePoint, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)

	var bytesReturned uint32
	r1, _, e1 := procDeviceIoControl.Call(
		uintptr(h),
		uintptr(fsctlSetReparsePoint),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		0, 0,
		uintptr(unsafe.Pointer(&bytesReturned)),
		0,
	)
	if r1 == 0 {
		if e1 != syscall.Errno(0) {
			return e1
		}
		return fmt.Errorf("DeviceIoControl(FSCTL_SET_REPARSE_POINT) failed")
	}
	return nil
}

// linkDirCrossVolume links linkPath (non-existing) to targetAbs (existing dir)
// using a junction first (no privileges needed, cross-volume NTFS), falling back
// to os.Symlink. It never copies files.
func linkDirCrossVolume(linkPath, targetAbs string) error {
	if err := os.Mkdir(linkPath, 0o755); err != nil {
		return err
	}
	jerr := createDirectoryJunction(linkPath, targetAbs)
	if jerr == nil {
		return nil
	}
	_ = os.Remove(linkPath)
	if serr := os.Symlink(targetAbs, linkPath); serr == nil {
		return nil
	} else {
		_ = os.Remove(linkPath)
		return fmt.Errorf("junction failed: %v; symlink failed: %v", jerr, serr)
	}
}

func cleanAbsPathServe(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(p)
}

// serveModelsDirForCheckpoint returns a --models directory whose
// diffusion_models/<basename(checkpoint)> resolves to the exact checkpoint file.
//
// Why this exists: with --start-free, tela serve defers loading weights until the
// first render request. At request time it re-resolves the request's bare "model"
// field by looking ONLY under <--models>/diffusion_models/<bare> ([explicit]),
// ignoring the startup --checkpoint directory and ModelPaths. When weights live
// on another drive or in a messy non-standard tree, <--models> often does not
// contain that checkpoint. To bridge that without touching ComfyUI-Shared and
// without copying tens of GB across drives, we expose a tiny view directory
// inside <WorkDir>/.serve_models/<hash>/ whose diffusion_models entry is a
// junction to filepath.Dir(checkpoint).
func serveModelsDirForCheckpoint(settings core.Settings, preferredModelsDir, checkpoint string) (string, error) {
	checkpoint = cleanAbsPathServe(checkpoint)
	base := filepath.Base(checkpoint)
	ckptDir := filepath.Dir(checkpoint)

	if strings.TrimSpace(preferredModelsDir) != "" {
		cand := filepath.Join(preferredModelsDir, "diffusion_models", base)
		if core.FileExists(cand) && sameExistingFile(cand, checkpoint) {
			return preferredModelsDir, nil
		}
	}

	if strings.TrimSpace(settings.WorkDir) == "" {
		return "", fmt.Errorf("serve model view needs non-empty WorkDir (checkpoint %s not under %s/diffusion_models)", checkpoint, preferredModelsDir)
	}
	key := strings.ToLower(ckptDir)
	sum := sha256.Sum256([]byte(key))
	viewRoot := filepath.Join(settings.WorkDir, ".serve_models", fmt.Sprintf("%x", sum[:8]))
	if err := os.MkdirAll(viewRoot, 0o755); err != nil {
		return "", fmt.Errorf("create serve model view root: %w", err)
	}
	linkPath := filepath.Join(viewRoot, "diffusion_models")

	if _, err := os.Lstat(linkPath); err == nil {
		// Remove only the link/empty dir itself; never recurse into a reparse point.
		if err := os.Remove(linkPath); err != nil {
			return "", fmt.Errorf("existing serve view path %s is not a removable junction/empty dir (refusing to delete contents): %w", linkPath, err)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("stat serve view link %s: %w", linkPath, err)
	}

	if err := linkDirCrossVolume(linkPath, ckptDir); err != nil {
		return "", fmt.Errorf("link serve diffusion_models view %s -> %s: %w", linkPath, ckptDir, err)
	}
	resolved := filepath.Join(linkPath, base)
	if !core.FileExists(resolved) || !sameExistingFile(resolved, checkpoint) {
		_ = os.Remove(linkPath)
		return "", fmt.Errorf("serve model view link did not resolve checkpoint %s", checkpoint)
	}
	return viewRoot, nil
}

func sameExistingFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(sa, sb)
}
