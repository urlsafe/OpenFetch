//go:build !windows

package sysinfo

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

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

func defaultDiskMount() string { return "/" }

func platformDisk(mount string) (total, free uint64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(mount, &st); err != nil {
		return 0, 0, false
	}
	bsize := uint64(st.Bsize)
	total = st.Blocks * bsize
	free = st.Bavail * bsize
	if free > total {
		free = total
	}
	return total, free, true
}

func platformMemory() (total, avail, swapTotal, swapUsed uint64, ok bool) {
	return 0, 0, 0, 0, false
}

func platformCPU() (model string, freq float64, threads, cores int) {
	return "Unknown CPU", 0, runtime.NumCPU(), runtime.NumCPU()
}

func platformShell() string { return "" }

func platformLocale() string { return "" }
