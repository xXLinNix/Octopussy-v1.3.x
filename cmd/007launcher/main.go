// Command 007launcher starts 007 First Light pointed at the local Octopussy
// server. By default it launches the game suspended, applies the two config
// patches in memory (Peacock-style) and resumes it, leaving the exe on disk
// untouched. With -patch it patches the exe on disk instead (keeping a .bak).
//
// Patches:
//
//	P1  "https://{0}"            -> "http://{0}"            (URL scheme builder)
//	P2  "kconf.ioi-cloud.com"    -> "127.0.0.1"             (config host slot)
//
// Usage:
//
//	007Launcher.exe                 launch (in-memory patch), starting Octopussy if needed
//	007Launcher.exe -patch          patch the game exe on disk (creates .bak)
//	007Launcher.exe -check          report patch state
//	007Launcher.exe -restore        restore the exe from its .bak
//	007Launcher.exe -exe <path>     override the game exe path
package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const defaultGameExe = `C:\Games\007 First Light\Retail\007FirstLight.exe`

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

func main() {
	exePath := flag.String("exe", "", "path to 007FirstLight.exe")
	doPatch := flag.Bool("patch", false, "patch the game exe on disk (keeps a .bak backup)")
	doCheck := flag.Bool("check", false, "report patch state and exit")
	doRestore := flag.Bool("restore", false, "restore the game exe from its .bak")
	noServer := flag.Bool("no-server", false, "do not try to start the Octopussy server")
	flag.Parse()

	exe := resolveExe(*exePath)
	if exe == "" {
		fail("game exe not found (use -exe <path> or place gamepath.txt next to this program)")
	}
	if _, err := os.Stat(exe); err != nil {
		fail("game exe not found: %v", err)
	}

	switch {
	case *doCheck:
		check(exe)
	case *doPatch:
		if err := patchFile(exe); err != nil {
			fail("%v", err)
		}
	case *doRestore:
		if err := restoreFile(exe); err != nil {
			fail("%v", err)
		}
	default:
		if !*noServer {
			ensureServer()
		}
		if err := launchPatched(exe); err != nil {
			fail("%v", err)
		}
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "007Launcher: "+format+"\n", args...)
	os.Exit(1)
}

// resolveExe picks the game exe: -exe, then gamepath.txt next to this program,
// then the default install path.
func resolveExe(flagPath string) string {
	if flagPath != "" {
		return flagPath
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if b, err := os.ReadFile(filepath.Join(dir, "gamepath.txt")); err == nil {
			if p := strings.TrimSpace(string(b)); p != "" {
				return p
			}
		}
	}
	return defaultGameExe
}

// findPatches returns the file offsets where the pattern and/or replacement
// occur.
func findPatches(img []byte) (orig, done []int) {
	for _, p := range patches {
		for i := 0; ; {
			j := indexBytes(img[i:], p.pattern)
			if j < 0 {
				break
			}
			orig = append(orig, i+j)
			i += j + 1
		}
		for i := 0; ; {
			j := indexBytes(img[i:], p.replace)
			if j < 0 {
				break
			}
			done = append(done, i+j)
			i += j + 1
		}
	}
	return orig, done
}

func indexBytes(haystack, needle []byte) int {
	n := len(needle)
	if n == 0 || len(haystack) < n {
		return -1
	}
	for i := 0; i <= len(haystack)-n; i++ {
		match := true
		for k := 0; k < n; k++ {
			if haystack[i+k] != needle[k] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func check(exe string) {
	img, err := os.ReadFile(exe)
	if err != nil {
		fail("read %s: %v", exe, err)
	}
	orig, done := findPatches(img)
	fmt.Printf("checking %s (%d bytes)\n", exe, len(img))
	for _, p := range patches {
		o, d := countPatch(img, p)
		fmt.Printf("  %-14s original=%d patched=%d\n", p.name, o, d)
	}
	_ = orig
	_ = done
}

func countPatch(img []byte, p patch) (orig, done int) {
	for i := 0; ; {
		j := indexBytes(img[i:], p.pattern)
		if j < 0 {
			break
		}
		orig++
		i += j + 1
	}
	for i := 0; ; {
		j := indexBytes(img[i:], p.replace)
		if j < 0 {
			break
		}
		done++
		i += j + 1
	}
	return
}

func patchFile(exe string) error {
	img, err := os.ReadFile(exe)
	if err != nil {
		return fmt.Errorf("read %s: %w", exe, err)
	}
	orig, done := findPatches(img)
	if len(orig) == 0 && len(done) > 0 {
		fmt.Println("already patched:", exe)
		return nil
	}
	if len(orig) == 0 {
		return errors.New("patch patterns not found — unsupported game build")
	}
	// Keep a pristine backup before the first modification.
	if _, err := os.Stat(exe + ".bak"); err != nil {
		if err := os.WriteFile(exe+".bak", img, 0o644); err != nil {
			return fmt.Errorf("write backup: %w", err)
		}
		fmt.Println("backup:", exe+".bak")
	}
	for _, p := range patches {
		for i := 0; ; {
			j := indexBytes(img[i:], p.pattern)
			if j < 0 {
				break
			}
			copy(img[i+j:], p.replace)
			fmt.Printf("  patched %s at 0x%X\n", p.name, i+j)
			i += j + len(p.pattern)
		}
	}
	if err := os.WriteFile(exe, img, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", exe, err)
	}
	fmt.Println("patched:", exe)
	return nil
}

func restoreFile(exe string) error {
	bak := exe + ".bak"
	if _, err := os.Stat(bak); err != nil {
		fmt.Println("no backup found at", bak, "- nothing to restore")
		return nil
	}
	img, err := os.ReadFile(bak)
	if err != nil {
		return err
	}
	if err := os.WriteFile(exe, img, 0o644); err != nil {
		return err
	}
	fmt.Println("restored", exe, "from", bak)
	return nil
}

// section is one PE section's mapping between file offsets and RVAs.
type section struct {
	va       uint32
	raw      uint32
	rawSize  uint32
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
			if indexBytes(img[off:min(off+len(patches[k].pattern), len(img))], patches[k].pattern) == 0 {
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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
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

// ensureServer starts Octopussy.exe from the launcher's directory when the
// local server is not answering on 127.0.0.1:80.
func ensureServer() {
	if serverUp() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	server := filepath.Join(filepath.Dir(exe), "Octopussy.exe")
	if _, err := os.Stat(server); err != nil {
		return
	}
	cmd := exec.Command(server)
	cmd.Dir = filepath.Dir(server)
	cmd.Env = append(os.Environ(), "OCTOPUSSY_ADDR=127.0.0.1:80")
	_ = cmd.Start()
	for i := 0; i < 20; i++ {
		time.Sleep(250 * time.Millisecond)
		if serverUp() {
			return
		}
	}
}

func serverUp() bool {
	c := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := c.Get("http://127.0.0.1/")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
