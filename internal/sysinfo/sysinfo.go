// Package sysinfo gathers Linux system information without external Go
// dependencies. Everything degrades gracefully when a source is unavailable.
package sysinfo

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Info is a snapshot of system facts. Static fields are collected once;
// dynamic fields are refreshed periodically.
type Info struct {
	User       string
	Hostname   string
	Distro     string
	Arch       string
	Kernel     string
	UptimeSec  float64
	Packages   string
	Shell      string
	Terminal   string
	Desktop    string
	Resolution string

	CPUModel   string
	CPUFreqGHz float64
	CPUThreads int
	CPUCores   int
	CPULoadPct float64
	LoadAvg    [3]float64
	CPUProc    string

	GPU string

	MemTotal  uint64
	MemUsed   uint64
	SwapTotal uint64
	SwapUsed  uint64

	DiskTotal uint64
	DiskUsed  uint64
	DiskMount string

	HasBattery   bool
	BatteryPct   int
	BatteryState string

	LocalIP string
	Iface   string

	Locale string
}

// CPUSampler computes CPU utilisation between successive /proc/stat reads.
type CPUSampler struct {
	prevTotal uint64
	prevIdle  uint64
	hasPrev   bool
}

// NewCPUSampler creates a sampler primed with the current counters.
func NewCPUSampler() *CPUSampler {
	s := &CPUSampler{}
	s.prime()
	return s
}

func (s *CPUSampler) prime() {
	total, idle, ok := readCPUTimes()
	if ok {
		s.prevTotal, s.prevIdle, s.hasPrev = total, idle, true
	}
}

// Sample returns CPU utilisation in percent over the interval since the last
// sample (or since construction).
func (s *CPUSampler) Sample() float64 {
	total, idle, ok := readCPUTimes()
	if !ok {
		return 0
	}
	if !s.hasPrev {
		s.prevTotal, s.prevIdle, s.hasPrev = total, idle, true
		return 0
	}
	dt := float64(total - s.prevTotal)
	di := float64(idle - s.prevIdle)
	s.prevTotal, s.prevIdle = total, idle
	if dt <= 0 {
		return 0
	}
	u := (dt - di) / dt * 100
	if u < 0 {
		u = 0
	}
	if u > 100 {
		u = 100
	}
	return u
}

func readCPUTimes() (total, idle uint64, ok bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	line := strings.SplitN(string(data), "\n", 2)[0]
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for i := 1; i < len(fields) && i <= 8; i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	return total, idle, true
}

// Collect gathers a complete snapshot. It takes roughly 100-300 ms because of
// a short CPU sampling window and a few quick version queries.
func Collect() Info {
	var i Info
	i.User = currentUser()
	i.Hostname, _ = os.Hostname()
	if i.Hostname == "" {
		i.Hostname = "linux"
	}
	i.Distro = readOSRelease()
	i.Arch = unameMachine()
	i.Kernel = unameRelease()
	i.UptimeSec = readUptime()
	i.Packages = readPackages()
	i.Shell = detectShell()
	i.Terminal = detectTerminal()
	i.Desktop = detectDesktop()
	i.Resolution = detectResolution()
	i.CPUModel, i.CPUFreqGHz, i.CPUThreads, i.CPUCores = readCPU()
	i.GPU = detectGPU()
	i.Locale = detectLocale()
	i.LocalIP, i.Iface = detectNetwork()
	i.DiskMount = "/"

	sampler := NewCPUSampler()
	time.Sleep(110 * time.Millisecond)
	i.CPULoadPct = sampler.Sample()
	i.Refresh()
	return i
}

// Refresh updates dynamic fields (uptime, load, memory, swap, disk, battery).
func (i *Info) Refresh() {
	i.UptimeSec = readUptime()
	readMemory(i)
	readDisk(i)
	readBattery(i)
	i.LoadAvg = readLoadAvg()
}

// RefreshDynamic updates everything that can change between plugin refreshes.
func (i *Info) RefreshDynamic(s *CPUSampler) {
	i.Refresh()
	if s != nil {
		i.CPULoadPct = s.Sample()
	}
}

func currentUser() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	if u := os.Getenv("LOGNAME"); u != "" {
		return u
	}
	if out, err := exec.Command("id", "-un").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	return "user"
}

func readOSRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		if data, err = os.ReadFile("/usr/lib/os-release"); err != nil {
			return "Linux"
		}
	}
	vals := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		vals[k] = v
	}
	if name := vals["PRETTY_NAME"]; name != "" {
		return name
	}
	if name := vals["NAME"]; name != "" {
		if ver := vals["VERSION_ID"]; ver != "" {
			return name + " " + ver
		}
		return name
	}
	return "Linux"
}

func unameRelease() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return "unknown"
	}
	return charsToString(u.Release[:])
}

func unameMachine() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err == nil {
		if s := charsToString(u.Machine[:]); s != "" {
			return s
		}
	}
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	case "386":
		return "i686"
	}
	return runtime.GOARCH
}

func charsToString(ca []int8) string {
	b := make([]byte, 0, len(ca))
	for _, c := range ca {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b)
}

func readUptime() float64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

func readPackages() string {
	// Arch Linux: one directory per installed package.
	if entries, err := os.ReadDir("/var/lib/pacman/local"); err == nil {
		n := 0
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), ".") {
				n++
			}
		}
		if n > 0 {
			return fmt.Sprintf("%d (pacman)", n)
		}
	}
	// Debian/Ubuntu.
	if f, err := os.Open("/var/lib/dpkg/status"); err == nil {
		defer f.Close()
		n := 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "Package: ") {
				n++
			}
		}
		if n > 0 {
			return fmt.Sprintf("%d (dpkg)", n)
		}
	}
	// Fedora/RHEL etc.
	if out, err := runQuick("rpm", "-qa"); err == nil {
		n := 0
		for _, l := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(l) != "" {
				n++
			}
		}
		if n > 0 {
			return fmt.Sprintf("%d (rpm)", n)
		}
	}
	return ""
}

var versionRe = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`)

func runQuick(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

// runQuickCombined captures stdout and stderr; some programs (e.g. xfce4-session)
// print their version banner on stderr.
func runQuickCombined(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

// pkgVersion looks up an installed package version without needing a display
// server (useful for Xfce components that refuse --version on a bare TTY).
func pkgVersion(pkg string) string {
	if out, err := runQuick("pacman", "-Q", pkg); err == nil {
		if m := versionRe.FindString(string(out)); m != "" {
			return m
		}
	}
	if out, err := runQuick("dpkg-query", "-W", "-f=${Version}", pkg); err == nil {
		if m := versionRe.FindString(string(out)); m != "" {
			return m
		}
	}
	if out, err := runQuick("rpm", "-q", "--qf", "%{VERSION}", pkg); err == nil {
		if m := versionRe.FindString(string(out)); m != "" {
			return m
		}
	}
	return ""
}

func xfceTerminalVersion() string {
	if out, err := runQuickCombined("xfce4-terminal", "--version"); err == nil {
		if m := versionRe.FindString(string(out)); m != "" {
			return m
		}
	}
	return pkgVersion("xfce4-terminal")
}

func detectShell() string {
	sh := os.Getenv("SHELL")
	if sh == "" {
		return "sh"
	}
	base := filepath.Base(sh)
	ver := ""
	if out, err := runQuickCombined(sh, "--version"); err == nil {
		first := strings.SplitN(string(out), "\n", 2)[0]
		if m := versionRe.FindString(first); m != "" {
			ver = m
		}
	}
	if ver != "" {
		return base + " " + ver
	}
	return base
}

var terminalNames = []struct{ match, name string }{
	{"xfce4-terminal", "xfce4-terminal"},
	{"gnome-terminal", "gnome-terminal"},
	{"konsole", "Konsole"},
	{"kitty", "kitty"},
	{"alacritty", "Alacritty"},
	{"wezterm", "WezTerm"},
	{"foot", "foot"},
	{"ghostty", "Ghostty"},
	{"xterm", "xterm"},
	{"urxvt", "urxvt"},
	{"tilix", "Tilix"},
	{"terminator", "Terminator"},
	{"sakura", "Sakura"},
	{"qterminal", "QTerminal"},
	{"lxterminal", "LXTerminal"},
	{"mate-terminal", "MATE Terminal"},
	{"kgx", "GNOME Console"},
	{"ptyxis", "Ptyxis"},
	{"contour", "Contour"},
	{"rio", "Rio"},
	{"tabby", "Tabby"},
}

func detectTerminal() string {
	// Explicit environment hints first.
	if tp := os.Getenv("TERM_PROGRAM"); tp != "" {
		switch strings.ToLower(tp) {
		case "wezterm":
			return "WezTerm"
		case "vscode":
			return "VS Code"
		case "kitty":
			return "kitty"
		case "ghostty":
			return "Ghostty"
		case "iterm.app":
			return "iTerm2"
		case "apple_terminal":
			return "Terminal.app"
		case "xfce4-terminal":
			name := "xfce4-terminal"
			if v := xfceTerminalVersion(); v != "" {
				name += " " + v
			}
			return name
		default:
			return tp
		}
	}
	// Walk up the process tree looking for a known terminal emulator.
	pid := os.Getpid()
	for depth := 0; depth < 10; depth++ {
		ppid, comm := parentOf(pid)
		if ppid <= 1 || comm == "" {
			break
		}
		low := strings.ToLower(comm)
		for _, t := range terminalNames {
			if strings.Contains(low, t.match) {
				name := t.name
				if t.match == "xfce4-terminal" {
					if v := xfceTerminalVersion(); v != "" {
						name += " " + v
					}
				}
				return name
			}
		}
		pid = ppid
	}
	if tv := os.Getenv("TERM"); tv != "" && tv != "dumb" && tv != "linux" {
		return tv
	}
	return "tty"
}

// parentOf reads the parent PID and command name for pid from /proc.
func parentOf(pid int) (int, string) {
	commBytes, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	statBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, strings.TrimSpace(string(commBytes))
	}
	// comm is the second field, wrapped in parentheses and may contain spaces.
	s := string(statBytes)
	idx := strings.LastIndex(s, ")")
	if idx < 0 || idx+2 >= len(s) {
		return 0, strings.TrimSpace(string(commBytes))
	}
	fields := strings.Fields(s[idx+2:])
	if len(fields) < 2 {
		return 0, strings.TrimSpace(string(commBytes))
	}
	ppid, _ := strconv.Atoi(fields[1])
	return ppid, strings.TrimSpace(string(commBytes))
}

func detectDesktop() string {
	raw := os.Getenv("XDG_CURRENT_DESKTOP")
	session := strings.ToUpper(os.Getenv("XDG_SESSION_TYPE"))
	if session == "" {
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			session = "WAYLAND"
		} else if os.Getenv("DISPLAY") != "" {
			session = "X11"
		}
	}
	pretty := ""
	parts := strings.Split(raw, ":")
	first := ""
	if len(parts) > 0 {
		first = parts[0]
	}
	switch strings.ToLower(first) {
	case "xfce":
		pretty = "Xfce"
		ver := ""
		if out, err := runQuickCombined("xfce4-session", "--version"); err == nil {
			// e.g. "xfce4-session 4.20.5 (Xfce 4.20)"
			ver = versionRe.FindString(string(out))
		}
		if ver == "" {
			ver = pkgVersion("xfce4-session")
		}
		if ver != "" {
			pretty += " " + ver
		}
	case "gnome":
		pretty = "GNOME"
	case "kde":
		pretty = "Plasma"
	case "cinnamon":
		pretty = "Cinnamon"
	case "mate":
		pretty = "MATE"
	case "lxqt":
		pretty = "LXQt"
	case "lxde":
		pretty = "LXDE"
	case "budgie":
		pretty = "Budgie"
	case "cosmic":
		pretty = "COSMIC"
	case "hyprland":
		pretty = "Hyprland"
	case "sway":
		pretty = "Sway"
	case "i3":
		pretty = "i3"
	case "awesome":
		pretty = "awesome"
	case "bspwm":
		pretty = "bspwm"
	case "openbox":
		pretty = "Openbox"
	case "unity":
		pretty = "Unity"
	default:
		if raw != "" {
			pretty = parts[0]
		}
	}
	if pretty == "" {
		return ""
	}
	switch session {
	case "X11":
		pretty += " (X11)"
	case "WAYLAND":
		pretty += " (Wayland)"
	case "TUI":
		pretty += " (TTY)"
	}
	return pretty
}

func detectResolution() string {
	dirs, _ := filepath.Glob("/sys/class/drm/card*-*")
	sort.Strings(dirs)
	var fallback string
	for _, d := range dirs {
		status, _ := os.ReadFile(filepath.Join(d, "status"))
		modes, err := os.ReadFile(filepath.Join(d, "modes"))
		if err != nil {
			continue
		}
		lines := strings.Fields(string(modes))
		if len(lines) == 0 {
			continue
		}
		mode := lines[0]
		if strings.TrimSpace(string(status)) == "connected" {
			return mode
		}
		if fallback == "" {
			fallback = mode
		}
	}
	if fallback != "" {
		return fallback
	}
	if out, err := runQuick("xrandr", "--current"); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "*") {
				f := strings.Fields(line)
				if len(f) > 0 {
					return f[0]
				}
			}
		}
	}
	return ""
}

func readCPU() (model string, freqGHz float64, threads, cores int) {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "Unknown CPU", 0, runtime.NumCPU(), runtime.NumCPU()
	}
	type coreKey struct{ phys, core string }
	seen := map[coreKey]bool{}
	physID, coreID := "", ""
	mhz := 0.0
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "processor":
			threads++
		case "model name":
			if model == "" {
				model = v
			}
		case "physical id":
			physID = v
		case "core id":
			coreID = v
		case "cpu MHz":
			if mhz == 0 {
				mhz, _ = strconv.ParseFloat(v, 64)
			}
		}
		if physID != "" && coreID != "" {
			seen[coreKey{physID, coreID}] = true
		}
	}
	cores = len(seen)
	if cores == 0 {
		cores = threads
	}
	if threads == 0 {
		threads = runtime.NumCPU()
		cores = threads
	}
	model = cleanCPUModel(model)
	if model == "" {
		model = "Unknown CPU"
	}
	freqGHz = parseCPUFreq(model, mhz)
	return
}

func cleanCPUModel(s string) string {
	s = strings.TrimSpace(s)
	for _, r := range []string{"(R)", "(TM)", "(tm)", " CPU"} {
		s = strings.ReplaceAll(s, r, "")
	}
	s = regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}

var atGHzRe = regexp.MustCompile(`@\s*([0-9.]+)\s*GHz`)

func parseCPUFreq(model string, mhz float64) float64 {
	if m := atGHzRe.FindStringSubmatch(model); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v
		}
	}
	if mhz > 0 {
		return mhz / 1000.0
	}
	return 0
}

func readLoadAvg() [3]float64 {
	var la [3]float64
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return la
	}
	f := strings.Fields(string(data))
	for k := 0; k < 3 && k < len(f); k++ {
		la[k], _ = strconv.ParseFloat(f[k], 64)
	}
	return la
}

func detectGPU() string {
	if out, err := runQuick("lspci", "-mm"); err == nil {
		var gpus []string
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.Contains(line, "VGA compatible controller") && !strings.Contains(line, "3D controller") && !strings.Contains(line, "Display controller") {
				continue
			}
			fields := quotedFields(line)
			if len(fields) < 5 {
				continue
			}
			class := fields[1]
			if !strings.Contains(class, "VGA") && !strings.Contains(class, "3D") && !strings.Contains(class, "Display") {
				continue
			}
			vendor := cleanPCIVendor(fields[2])
			device := strings.TrimSpace(fields[3])
			if device == "" || strings.EqualFold(device, vendor) {
				gpus = append(gpus, vendor)
			} else if vendor != "" && !strings.HasPrefix(strings.ToLower(device), strings.ToLower(vendor)) {
				gpus = append(gpus, vendor+" "+device)
			} else {
				gpus = append(gpus, device)
			}
		}
		if len(gpus) > 0 {
			return strings.Join(dedupe(gpus), " · ")
		}
	}
	// Fallback: PCI IDs from sysfs.
	dirs, _ := filepath.Glob("/sys/class/drm/card*/device")
	vendorNames := map[string]string{
		"0x8086": "Intel", "0x10de": "NVIDIA", "0x1002": "AMD", "0x1af4": "Red Hat",
		"0x1234": "QEMU", "0x15ad": "VMware", "0x80ee": "VirtualBox",
	}
	var gpus []string
	for _, d := range dirs {
		vb, err := os.ReadFile(filepath.Join(d, "vendor"))
		if err != nil {
			continue
		}
		vendor := strings.TrimSpace(string(vb))
		name := vendorNames[vendor]
		if name == "" {
			name = "GPU"
		}
		gpus = append(gpus, fmt.Sprintf("%s (%s)", name, strings.TrimPrefix(vendor, "0x")))
	}
	return strings.Join(dedupe(gpus), " · ")
}

func quotedFields(line string) []string {
	var out []string
	i := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		if line[i] == '"' {
			j := i + 1
			for j < len(line) && line[j] != '"' {
				j++
			}
			out = append(out, line[i+1:j])
			if j < len(line) {
				j++
			}
			i = j
		} else {
			j := i
			for j < len(line) && line[j] != ' ' && line[j] != '\t' {
				j++
			}
			out = append(out, line[i:j])
			i = j
		}
	}
	return out
}

func cleanPCIVendor(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case strings.HasPrefix(v, "Intel"):
		return "Intel"
	case strings.Contains(v, "Advanced Micro Devices") || strings.Contains(v, "ATI"):
		return "AMD"
	case strings.HasPrefix(v, "NVIDIA"):
		return "NVIDIA"
	case strings.HasPrefix(v, "Red Hat"):
		return "Red Hat"
	case strings.HasPrefix(v, "VMware"):
		return "VMware"
	case strings.HasPrefix(v, "VirtualBox"):
		return "VirtualBox"
	case strings.HasPrefix(v, "QEMU"):
		return "QEMU"
	}
	for _, suf := range []string{" Corporation", ", Inc.", " Inc.", " Ltd.", " Ltd", " Co., Ltd."} {
		v = strings.TrimSuffix(v, suf)
	}
	return v
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func readMeminfo() map[string]uint64 {
	m := map[string]uint64{}
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(v)
		if len(f) == 0 {
			continue
		}
		n, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		// Values are in kB (KiB).
		m[strings.TrimSpace(k)] = n * 1024
	}
	return m
}

func readMemory(i *Info) {
	m := readMeminfo()
	total := m["MemTotal"]
	avail, ok := m["MemAvailable"]
	if !ok {
		avail = m["MemFree"] + m["Buffers"] + m["Cached"] + m["SReclaimable"]
	}
	if avail > total {
		avail = total
	}
	i.MemTotal = total
	i.MemUsed = total - avail
	i.SwapTotal = m["SwapTotal"]
	if m["SwapFree"] <= m["SwapTotal"] {
		i.SwapUsed = m["SwapTotal"] - m["SwapFree"]
	}
}

func readDisk(i *Info) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(i.DiskMount, &st); err != nil {
		return
	}
	bsize := uint64(st.Bsize)
	total := st.Blocks * bsize
	free := st.Bavail * bsize
	if free > total {
		free = total
	}
	i.DiskTotal = total
	i.DiskUsed = total - free
}

func readBattery(i *Info) {
	dirs, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, d := range dirs {
		typ, _ := os.ReadFile(filepath.Join(d, "type"))
		if strings.TrimSpace(string(typ)) != "Battery" {
			continue
		}
		capB, err := os.ReadFile(filepath.Join(d, "capacity"))
		if err != nil {
			continue
		}
		pct, err := strconv.Atoi(strings.TrimSpace(string(capB)))
		if err != nil {
			continue
		}
		status, _ := os.ReadFile(filepath.Join(d, "status"))
		i.HasBattery = true
		i.BatteryPct = pct
		i.BatteryState = strings.TrimSpace(string(status))
		return
	}
	i.HasBattery = false
}

func detectLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return "C"
}

func detectNetwork() (ip, iface string) {
	defaultIface := ""
	if data, err := os.ReadFile("/proc/net/route"); err == nil {
		lines := strings.Split(string(data), "\n")
		for _, line := range lines[1:] {
			f := strings.Fields(line)
			if len(f) >= 2 && f[1] == "00000000" {
				defaultIface = f[0]
				break
			}
		}
	}
	ifc, err := net.InterfaceByName(defaultIface)
	if err == nil {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil && !v4.IsLoopback() {
				return v4.String(), ifc.Name
			}
		}
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil && !v4.IsLoopback() {
				return v4.String(), ifc.Name
			}
		}
	}
	return "", ""
}

// DistroID returns a lowercase identifier such as "arch" derived from
// /etc/os-release, falling back to the distro name.
func DistroID() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "ID=") {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "ID=")), `"'`)
		}
	}
	return ""
}
