package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type edition int

const (
	anyEdition edition = iota
	steam
	xbox
)

const (
	simulatorEXE  = "FlightSimulator2024.exe"
	steamURL      = "steam://rungameid/2537590"
	packageFamily = "Microsoft.Limitless_8wekyb3d8bbwe"
	xboxAppID     = packageFamily + "!App"
)

var editionNames = [...]string{"", "Steam", "Xbox"}
var errNoInstall = errors.New("MSFS 2024 was not found. Choose its executable")
var libraryPaths = regexp.MustCompile("(?im)^\\s*\"(?:path|[0-9]+)\"[ \\t]+\"([^\"]+)\"")
var installDir = regexp.MustCompile("(?im)^\\s*\"installdir\"[ \\t]+\"([^\"]+)\"")
var manifestID = regexp.MustCompile("(?im)^\\s*\"appid\"[ \\t]+\"([^\"]+)\"")

type install struct {
	exe        string
	edition    edition
	registered bool
}

var kernel = windows.NewLazySystemDLL("kernel32.dll")
var ole = windows.NewLazySystemDLL("ole32.dll")

// standardConfigs keeps the edition tied to the configuration it owns
func standardConfigs() [3]string {
	var paths [3]string
	if dir := os.Getenv("APPDATA"); dir != "" {
		paths[steam] = filepath.Join(dir, "Microsoft Flight Simulator 2024", "UserCfg.opt")
	}
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		paths[xbox] = filepath.Join(dir, "Packages", packageFamily, "LocalCache", "UserCfg.opt")
	}
	return paths
}

// fileExists excludes directories from remembered configuration selections
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// configEdition identifies the edition only for a known standard location
func configEdition(path string) edition {
	paths := standardConfigs()
	if path != "" {
		for _, source := range []edition{steam, xbox} {
			if strings.EqualFold(filepath.Clean(path), paths[source]) {
				return source
			}
		}
	}
	return anyEdition
}

// selectConfig checks the live standard configs before a remembered custom path
func selectConfig(saved string) string {
	paths := standardConfigs()
	for _, name := range []string{strings.TrimSpace(os.Getenv("BORDERLESSFS_USERCFG")), paths[steam], paths[xbox], saved} {
		if fileExists(name) {
			return name
		}
	}
	return ""
}

// matchStartupConfig keeps the selector on the edition automatic discovery will launch
func matchStartupConfig(config, saved string, route edition) string {
	source := configEdition(config)
	// The override can deliberately point to a config from another edition
	if source == anyEdition || route == anyEdition || route == source ||
		config == strings.TrimSpace(os.Getenv("BORDERLESSFS_USERCFG")) {
		return config
	}
	path := standardConfigs()[route]
	if fileExists(path) {
		return path
	}
	// A remembered custom config remains useful before the first simulator run
	if configEdition(saved) == anyEdition && fileExists(saved) {
		return saved
	}
	return ""
}

// checkEXE accepts the 2024 binary name and excludes legacy installs and aliases
func checkEXE(path string) error {
	name := filepath.Base(path)
	if strings.EqualFold(name, "FlightSimulator.exe") || strings.EqualFold(name, "flightsim.exe") {
		return errors.New("That executable is for MSFS 2020. Choose FlightSimulator2024.exe")
	}
	if !strings.EqualFold(name, simulatorEXE) {
		return errors.New("Choose FlightSimulator2024.exe")
	}
	for _, part := range strings.Split(strings.ToLower(filepath.Clean(path)), string(filepath.Separator)) {
		if part == "microsoftflightsimulator" || part == "microsoft flight simulator" ||
			strings.HasPrefix(part, "microsoft.flightsimulator_") {
			return errors.New("That folder belongs to MSFS 2020")
		}
		if part == "windowsapps" {
			return fmt.Errorf("Windows protects this executable. Use the installed Xbox launch route: %w", os.ErrPermission)
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("The selected path is an alias or an empty file")
	}
	if !isX64EXE(file) {
		return errors.New("The selected file is not a Windows x64 executable")
	}
	return nil
}

// isX64EXE checks the headers without loading the executable or reading its contents into memory
func isX64EXE(file *os.File) bool {
	var dos [64]byte
	if _, err := file.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return false
	}
	offset := int64(binary.LittleEndian.Uint32(dos[60:]))
	var header [26]byte
	if offset < 64 {
		return false
	}
	if _, err := file.ReadAt(header[:], offset); err != nil || string(header[:4]) != "PE\x00\x00" {
		return false
	}
	attributes := binary.LittleEndian.Uint16(header[22:])
	return binary.LittleEndian.Uint16(header[4:]) == 0x8664 && // AMD64
		binary.LittleEndian.Uint16(header[20:]) >= 2 &&
		attributes&0x2002 == 0x0002 && // executable image, no DLL
		binary.LittleEndian.Uint16(header[24:]) == 0x20b // PE32+
}

// uniqueDirectories handles Steam roots discovered through more than one source
func uniqueDirectories(paths []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if path != "" {
			path = filepath.Clean(path)
			key := strings.ToLower(path)
			if !seen[key] {
				seen[key] = true
				result = append(result, path)
			}
		}
	}
	return result
}

// steamRoots honors per-user Steam installations and the Windows defaults
func steamRoots() []string {
	var roots []string
	if key, err := registry.OpenKey(registry.CURRENT_USER, "Software\\Valve\\Steam", registry.QUERY_VALUE); err == nil {
		path, _, _ := key.GetStringValue("SteamPath")
		roots = append(roots, path)
		_ = key.Close()
	}
	roots = append(roots, os.Getenv("SteamPath"), os.Getenv("STEAM_PATH"))
	for _, name := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if dir := os.Getenv(name); dir != "" {
			roots = append(roots, filepath.Join(dir, "Steam"))
		}
	}
	return uniqueDirectories(roots)
}

// steamLibraries reads modern and legacy library locations from Steam metadata
func steamLibraries(roots []string) []string {
	var libraries []string
	for _, root := range roots {
		libraries = append(libraries, root)
		for _, parent := range []string{"steamapps", "config"} {
			contents, _ := os.ReadFile(filepath.Join(root, parent, "libraryfolders.vdf"))
			for _, match := range libraryPaths.FindAllSubmatch(contents, -1) {
				path := strings.ReplaceAll(string(match[1]), "\\\\", "\\")
				if filepath.IsAbs(path) {
					libraries = append(libraries, path)
				}
			}
		}
	}
	return uniqueDirectories(libraries)
}

// steamInstall prioritizes manifest directories and gates the protocol on a manifest
func steamInstall(libraries []string) install {
	found := install{edition: steam}
	var manifestDirs, commonDirs []string
	for _, library := range libraries {
		apps := filepath.Join(library, "steamapps")
		common := filepath.Join(apps, "common")
		commonDirs = append(commonDirs, common)
		data, _ := os.ReadFile(filepath.Join(apps, "appmanifest_2537590.acf"))
		dir := installDir.FindSubmatch(data)
		id := manifestID.FindSubmatch(data)
		if len(dir) != 2 || (len(id) == 2 && string(id[1]) != "2537590") {
			continue
		}
		name := strings.TrimSpace(string(dir[1]))
		// Steam's installdir is one directory under steamapps/common
		if name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\:") {
			found.registered = true
			manifestDirs = append(manifestDirs, filepath.Join(common, name))
		}
	}
	dirs := manifestDirs
	for _, common := range commonDirs {
		for _, name := range []string{"MSFS2024", "Limitless", "Microsoft Flight Simulator 2024"} {
			dirs = append(dirs, filepath.Join(common, name))
		}
	}
	found.exe = findEXE(dirs)
	return found
}

// findEXE checks the two install layouts without searching unrelated directories
func findEXE(dirs []string) string {
	for _, dir := range uniqueDirectories(dirs) {
		for _, path := range []string{filepath.Join(dir, simulatorEXE), filepath.Join(dir, "Content", simulatorEXE)} {
			if checkEXE(path) == nil {
				return path
			}
		}
	}
	return ""
}

// localDrives avoids probing disconnected network shares and optical media
func localDrives() []string {
	var result []string
	if configured := os.Getenv("BORDERLESSFS_XBOX_DRIVES"); configured != "" {
		for _, drive := range strings.FieldsFunc(strings.ToUpper(configured), func(r rune) bool { return r == ';' || r == ',' }) {
			drive = strings.TrimRight(strings.TrimSpace(drive), ":\\")
			if len(drive) == 1 && drive[0] >= 'A' && drive[0] <= 'Z' {
				result = append(result, drive+":\\")
			}
		}
		return uniqueDirectories(result)
	}
	mask, _, _ := kernel.NewProc("GetLogicalDrives").Call()
	for i := range 26 {
		if mask&(1<<i) != 0 {
			root := string(rune('A'+i)) + ":\\"
			ptr, _ := windows.UTF16PtrFromString(root)
			if kind := windows.GetDriveType(ptr); kind == windows.DRIVE_FIXED || kind == windows.DRIVE_REMOVABLE {
				result = append(result, root)
			}
		}
	}
	return result
}

// xboxPackage queries registered packages for the current user
func xboxPackage() (bool, []string) {
	family, _ := windows.UTF16PtrFromString(packageFamily)
	query := kernel.NewProc("GetPackagesByPackageFamily")
	var count, chars uint32
	status, _, _ := query.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&chars)), 0)
	if status != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || count == 0 || chars == 0 {
		return false, nil
	}
	names, buffer := make([]*uint16, count), make([]uint16, chars)
	status, _, _ = query.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&chars)), uintptr(unsafe.Pointer(&buffer[0])))
	if status != 0 || count == 0 {
		return false, nil
	}
	pathQuery := kernel.NewProc("GetPackagePathByFullName")
	var dirs []string
	for _, name := range names[:count] {
		var length uint32
		status, _, _ := pathQuery.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&length)), 0)
		if status == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) && length > 0 {
			path := make([]uint16, length)
			status, _, _ = pathQuery.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&path[0])))
			if status == 0 {
				dirs = append(dirs, windows.UTF16ToString(path))
			}
		}
	}
	runtime.KeepAlive(buffer)
	return true, dirs
}

// xboxInstall combines package registration and known Xbox Games layouts
func xboxInstall() install {
	registered, dirs := xboxPackage()
	for _, drive := range localDrives() {
		for _, name := range []string{"Microsoft Flight Simulator 2024", "Limitless"} {
			dirs = append(dirs, filepath.Join(drive, "XboxGames", name))
		}
	}
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if root := os.Getenv(name); root != "" {
			dirs = append(dirs, filepath.Join(root, "Microsoft Games", "Microsoft Flight Simulator 2024"))
		}
	}
	return install{exe: findEXE(dirs), edition: xbox, registered: registered}
}

// autoDiscoveryDisabled isolates fixture runs from the machine's installed games
func autoDiscoveryDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("BORDERLESSFS_NO_AUTODETECT"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// executableEdition identifies the install family from a known directory layout
func executableEdition(path string) edition {
	clean := "/" + strings.ToLower(filepath.ToSlash(filepath.Clean(path))) + "/"
	switch {
	case strings.Contains(clean, "/steamapps/common/"):
		return steam
	case strings.Contains(clean, "/xboxgames/"), strings.Contains(clean, "/windowsapps/microsoft.limitless_"), strings.Contains(clean, "/microsoft games/"):
		return xbox
	default:
		return anyEdition
	}
}

// discovery keeps an explicit launch retry in its edition and otherwise finds installed copies
func discovery(config string, retry edition) []install {
	if autoDiscoveryDisabled() {
		return nil
	}
	if retry != anyEdition {
		return []install{detectInstallation(retry)}
	}
	if source := configEdition(config); source != anyEdition {
		matching := detectInstallation(source)
		// A stale standard config should not hide the only installed edition
		if matching.exe != "" || matching.registered {
			return []install{matching}
		}
		if source == steam {
			return []install{detectInstallation(xbox)}
		}
		return []install{detectInstallation(steam)}
	}
	return []install{detectInstallation(steam), detectInstallation(xbox)}
}

// detectInstallation scans only the requested edition's known locations
func detectInstallation(source edition) install {
	if source == xbox {
		return xboxInstall()
	}
	return steamInstall(steamLibraries(steamRoots()))
}

type launchTarget struct {
	exe        string
	route      edition
	configured bool
}

// resolveLaunch picks a native target or a detected edition's registered route
func resolveLaunch(selected string, installs []install) launchTarget {
	if checkEXE(selected) == nil {
		return launchTarget{exe: selected, configured: true}
	}
	for _, candidate := range installs {
		if candidate.exe != "" {
			return launchTarget{exe: candidate.exe, route: candidate.edition}
		}
	}
	// A protocol is a fallback when no direct executable is available
	for _, candidate := range installs {
		if candidate.registered {
			return launchTarget{route: candidate.edition}
		}
	}
	return launchTarget{}
}

// preferredEXE gives an explicit selection precedence over discovery
func preferredEXE(saved string) string {
	if override := strings.TrimSpace(os.Getenv("BORDERLESSFS_SIM_EXE")); checkEXE(override) == nil {
		return override
	}
	return saved
}

// launchSelected retries an inaccessible executable only through an eligible detected installation
func launchSelected(config, selected string) (string, error) {
	retry := anyEdition
	if selected != "" && checkEXE(selected) == nil {
		err := startEXE(selected)
		if err == nil {
			return "Launch requested for " + simulatorEXE, nil
		}
		retry = executableEdition(selected)
		if !isUnavailable(err) || retry == anyEdition {
			return "", err
		}
	}

	installs := discovery(config, retry)
	for _, candidate := range installs {
		if candidate.exe != "" && !strings.EqualFold(candidate.exe, selected) {
			err := startEXE(candidate.exe)
			if err == nil {
				return "Launch requested for " + simulatorEXE, nil
			}
			if !isUnavailable(err) {
				return "", err
			}
		}
	}
	var routeErr error
	// Try registered routes after exhausting the direct candidates
	for _, candidate := range installs {
		if candidate.registered {
			if err := launchVia(candidate.edition); err != nil {
				routeErr = errors.Join(routeErr, fmt.Errorf("%s launch failed: %w", editionNames[candidate.edition], err))
				continue
			}
			return "Launch requested through " + editionNames[candidate.edition], nil
		}
	}
	if routeErr != nil {
		return "", routeErr
	}
	if selected != "" {
		return "", fmt.Errorf("%w. The selected executable is unavailable", errNoInstall)
	}
	return "", errNoInstall
}

// isUnavailable distinguishes access failures from an invalid program
func isUnavailable(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ELEVATION_REQUIRED) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_PATH_NOT_FOUND)
}

// startEXE uses the simulator folder as its working directory
func startEXE(path string) error {
	command := exec.Command(path)
	command.Dir = filepath.Dir(path)
	if err := command.Start(); err != nil {
		return fmt.Errorf("could not start %s: %w", simulatorEXE, err)
	}
	_ = command.Process.Release()
	return nil
}

// launchVia sends the detected edition's documented Windows launch request
func launchVia(route edition) error {
	if route == steam {
		verb, _ := windows.UTF16PtrFromString("open")
		url, _ := windows.UTF16PtrFromString(steamURL)
		return windows.ShellExecute(0, verb, url, nil, nil, windows.SW_SHOWNORMAL)
	}
	return activateXbox()
}

// activateXbox returns Windows' activation result for the registered game
func activateXbox() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initialize := ole.NewProc("CoInitializeEx")
	result, _, _ := initialize.Call(0, 2)
	if int32(result) < 0 {
		return fmt.Errorf("COM initialization returned 0x%08x", uint32(result))
	}
	defer ole.NewProc("CoUninitialize").Call()

	class, _ := windows.GUIDFromString("{45BA127D-10A8-46EA-8AB7-56EA9078943C}")
	iface, _ := windows.GUIDFromString("{2e941141-7f97-4756-ba1d-9decde894a3d}")
	var manager *struct{ methods *[4]uintptr }
	result, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 1,
		uintptr(unsafe.Pointer(&iface)), uintptr(unsafe.Pointer(&manager)))
	if int32(result) < 0 {
		return fmt.Errorf("could not create the activation manager (0x%08x)", uint32(result))
	}
	defer syscall.SyscallN(manager.methods[2], uintptr(unsafe.Pointer(manager)))
	app, _ := windows.UTF16PtrFromString(xboxAppID)
	var pid uint32
	result, _, _ = syscall.SyscallN(manager.methods[3], uintptr(unsafe.Pointer(manager)),
		uintptr(unsafe.Pointer(app)), 0, 0, uintptr(unsafe.Pointer(&pid)))
	if int32(result) < 0 {
		return fmt.Errorf("Windows rejected activation (0x%08x)", uint32(result))
	}
	return nil
}
