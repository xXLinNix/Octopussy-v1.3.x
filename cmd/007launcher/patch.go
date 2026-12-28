//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type patch struct {
	name    string
	pattern []byte
	replace []byte
}

var patches = []patch{
	{
		name:    "P1-url-scheme",
		pattern: []byte("https://{0}\x00\x00\x00\x00\x00"),
		replace: []byte("http://{0}\x00\x00\x00\x00\x00\x00"),
	},
	{
		name:    "P2-config-host",
		pattern: []byte("kconf.ioi-cloud.com\x00"),
		replace: append([]byte("127.0.0.1\x00"), make([]byte, 10)...),
	},
}

// findPatches returns the file offsets where the pattern and/or replacement
// occur.
func findPatches(img []byte) (orig, done []int) {
	for _, p := range patches {
		for i := 0; ; {
			j := bytes.Index(img[i:], p.pattern)
			if j < 0 {
				break
			}
			orig = append(orig, i+j)
			i += j + 1
		}
		for i := 0; ; {
			j := bytes.Index(img[i:], p.replace)
			if j < 0 {
				break
			}
			done = append(done, i+j)
			i += j + 1
		}
	}
	return orig, done
}

// countPatch returns how often a patch's original and patched bytes occur.
func countPatch(img []byte, p patch) (orig, done int) {
	return bytes.Count(img, p.pattern), bytes.Count(img, p.replace)
}

const (
	stateOriginal = "original"
	statePatched  = "patched"
	stateUnknown  = "unknown"
)

// patchState classifies a game exe image. Anything but "every patch site is
// original" or "every patch site is patched" is unknown.
func patchState(img []byte) string {
	allOrig, allDone := true, true
	for _, p := range patches {
		o, d := countPatch(img, p)
		allOrig = allOrig && o > 0 && d == 0
		allDone = allDone && d > 0 && o == 0
	}
	switch {
	case allOrig:
		return stateOriginal
	case allDone:
		return statePatched
	default:
		return stateUnknown
	}
}

func check(exe string) error {
	img, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	fmt.Printf("checking %s (%d bytes): %s\n", exe, len(img), patchState(img))
	for _, p := range patches {
		o, d := countPatch(img, p)
		fmt.Printf("  %-14s original=%d patched=%d\n", p.name, o, d)
	}
	return nil
}

// patchFile patches the exe on disk. The .bak always holds the original bytes
// of the build being patched; a .bak left over from another build is renamed.
func patchFile(exe string) error {
	img, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if patchState(img) == statePatched {
		fmt.Println("already patched:", exe)
		return nil
	}
	if orig, _ := findPatches(img); len(orig) == 0 {
		return errors.New("patch patterns not found — unsupported game build")
	}
	bak := exe + ".bak"
	old, readErr := os.ReadFile(bak)
	if readErr != nil || !bytes.Equal(old, img) {
		if readErr == nil {
			if err := os.Rename(bak, bak+"-"+time.Now().Format("20060102-150405")); err != nil {
				return fmt.Errorf("set aside old backup: %w", err)
			}
		}
		if err := writeFileAtomic(bak, img); err != nil {
			return fmt.Errorf("write backup: %w", err)
		}
		fmt.Println("backup:", bak)
	}
	for _, p := range patches {
		img = bytes.ReplaceAll(img, p.pattern, p.replace)
	}
	if err := writeFileAtomic(exe, img); err != nil {
		return err
	}
	fmt.Println("patched:", exe)
	return nil
}

// restoreFile undoes the on-disk patch by writing the original bytes back in
// place. The .bak is not copied over the exe: after a game update it belongs to
// an older build and would downgrade the game.
func restoreFile(exe string) error {
	img, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if patchState(img) == stateOriginal {
		fmt.Println("not patched, nothing to restore:", exe)
		return nil
	}
	for _, p := range patches {
		if o, d := countPatch(img, p); o != 0 || d != 1 {
			return errors.New("the exe does not look like one patched by this launcher; verify the game files in Steam or Epic instead")
		}
		img = bytes.ReplaceAll(img, p.replace, p.pattern)
	}
	if err := writeFileAtomic(exe, img); err != nil {
		return err
	}
	fmt.Println("restored:", exe)
	return nil
}

// writeFileAtomic writes next to path and renames, so an interrupted write
// never leaves a truncated file behind.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// section is one PE section's mapping between file offsets and RVAs.
type section struct {
	va      uint32
	raw     uint32
	rawSize uint32
}

func parseSections(img []byte) ([]section, error) {
	if len(img) < 0x40 || img[0] != 'M' || img[1] != 'Z' {
		return nil, errors.New("not a PE file")
	}
	peOff := int(binary.LittleEndian.Uint32(img[0x3C:]))
	if peOff+24 > len(img) || string(img[peOff:peOff+4]) != "PE\x00\x00" {
		return nil, errors.New("bad PE header")
	}
	numSections := int(binary.LittleEndian.Uint16(img[peOff+6:]))
	optSize := int(binary.LittleEndian.Uint16(img[peOff+20:]))
	secOff := peOff + 24 + optSize
	var out []section
	for i := 0; i < numSections; i++ {
		off := secOff + i*40
		if off+40 > len(img) {
			break
		}
		s := section{
			va:      binary.LittleEndian.Uint32(img[off+12:]),
			rawSize: binary.LittleEndian.Uint32(img[off+16:]),
			raw:     binary.LittleEndian.Uint32(img[off+20:]),
		}
		out = append(out, s)
	}
	return out, nil
}

func fileOffsetToRVA(secs []section, off int) (uint32, bool) {
	for _, s := range secs {
		if uint32(off) >= s.raw && uint32(off) < s.raw+s.rawSize {
			return s.va + (uint32(off) - s.raw), true
		}
	}
	return 0, false
}

// launchPatched starts the game suspended, writes the patches into its mapped
// .rdata, and resumes it.
func launchPatched(exe string) error {
	img, err := os.ReadFile(exe)
	if err != nil {
		return fmt.Errorf("read %s: %w", exe, err)
	}
	orig, done := findPatches(img)
	if len(orig) == 0 {
		if len(done) > 0 {
			fmt.Println("exe is already patched on disk; launching it directly")
			return runDirect(exe)
		}
		return errors.New("patch patterns not found — unsupported game build")
	}
	secs, err := parseSections(img)
	if err != nil {
		return err
	}

	appName, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_SUSPENDED)
	err = windows.CreateProcess(appName, nil, nil, nil, false, flags, nil, windows.StringToUTF16Ptr(filepath.Dir(exe)), &si, &pi)
	if err != nil {
		return fmt.Errorf("CreateProcess: %w", err)
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)

	base, err := moduleBase(pi.Process)
	if err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		return fmt.Errorf("find module base: %w", err)
	}
	fmt.Printf("launched pid %d, base 0x%X\n", pi.ProcessId, base)

	patched := 0
	for i := 0; i < len(orig); i++ {
		off := orig[i]
		// Find the patch this offset belongs to.
		var p *patch
		for k := range patches {
			if bytes.Index(img[off:min(off+len(patches[k].pattern), len(img))], patches[k].pattern) == 0 {
				p = &patches[k]
				break
			}
		}
		if p == nil {
			continue
		}
		rva, ok := fileOffsetToRVA(secs, off)
		if !ok {
			fmt.Printf("  warning: offset 0x%X is not inside a mapped section; skipped\n", off)
			continue
		}
		addr := base + uintptr(rva)
		var old uint32
		if err := windows.VirtualProtectEx(pi.Process, addr, uintptr(len(p.replace)), windows.PAGE_READWRITE, &old); err != nil {
			_ = windows.TerminateProcess(pi.Process, 1)
			return fmt.Errorf("VirtualProtectEx 0x%X: %w", addr, err)
		}
		if err := windows.WriteProcessMemory(pi.Process, addr, &p.replace[0], uintptr(len(p.replace)), nil); err != nil {
			_ = windows.TerminateProcess(pi.Process, 1)
			return fmt.Errorf("WriteProcessMemory 0x%X: %w", addr, err)
		}
		_ = windows.VirtualProtectEx(pi.Process, addr, uintptr(len(p.replace)), old, &old)
		fmt.Printf("  patched %s at 0x%X (rva 0x%X)\n", p.name, addr, rva)
		patched++
	}
	if patched == 0 {
		_ = windows.TerminateProcess(pi.Process, 1)
		return errors.New("nothing patched")
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		return fmt.Errorf("ResumeThread: %w", err)
	}
	fmt.Println("resumed; the game is running against Octopussy")
	return nil
}

func runDirect(exe string) error {
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}

// processBasicInfo mirrors PROCESS_BASIC_INFORMATION (x64).
type processBasicInfo struct {
	ExitStatus                   uintptr
	PebBaseAddress               uintptr
	AffinityMask                 uintptr
	BasePriority                 uintptr
	UniqueProcessId              uintptr
	InheritedFromUniqueProcessId uintptr
}

// moduleBase returns the load address of the main executable of the process
// (PEB.ImageBaseAddress). Toolhelp is not usable here because a process created
// suspended has not had its loader initialise the module list yet.
func moduleBase(h windows.Handle) (uintptr, error) {
	ntdll := windows.NewLazySystemDLL("ntdll.dll")
	ntQuery := ntdll.NewProc("NtQueryInformationProcess")
	var pbi processBasicInfo
	var retLen uint32
	status, _, _ := ntQuery.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&pbi)), unsafe.Sizeof(pbi), uintptr(unsafe.Pointer(&retLen)))
	if status != 0 {
		return 0, fmt.Errorf("NtQueryInformationProcess: 0x%X", status)
	}
	var base uintptr
	var n uintptr
	if err := windows.ReadProcessMemory(h, pbi.PebBaseAddress+0x10, (*byte)(unsafe.Pointer(&base)), unsafe.Sizeof(base), &n); err != nil {
		return 0, fmt.Errorf("read ImageBaseAddress: %w", err)
	}
	return base, nil
}
