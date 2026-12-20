//go:build windows

package sysinfo

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	ntdll                        = syscall.NewLazyDLL("ntdll.dll")
	procRtlGetVersion            = ntdll.NewProc("RtlGetVersion")
	procGetTickCount64           = kernel32.NewProc("GetTickCount64")
	procGetDiskFreeSpaceExW      = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGlobalMemoryStatusEx     = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetUserDefaultLocaleName = kernel32.NewProc("GetUserDefaultLocaleName")
)

type osVersionInfoEx struct {
	Size             uint32
	MajorVersion     uint32
	MinorVersion     uint32
	BuildNumber      uint32
	PlatformID       uint32
	CSDVersion       [128]uint16
	ServicePackMajor uint16
	ServicePackMinor uint16
	SuiteMask        uint16
	ProductType      byte
	Reserved         byte
}

func windowsVersion() (major, minor, build uint32) {
	info := osVersionInfoEx{Size: uint32(unsafe.Sizeof(osVersionInfoEx{}))}
	r1, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&info)))
	if r1 != 0 {
		return 10, 0, 0
	}
	return info.MajorVersion, info.MinorVersion, info.BuildNumber
}

func readOSRelease() string {
	major, minor, build := windowsVersion()
	switch {
	case major >= 10 && build >= 22000:
		return "Windows 11"
	case major >= 10:
		return "Windows 10"
	case major == 6 && minor == 3:
		return "Windows 8.1"
	case major == 6 && minor == 2:
		return "Windows 8"
	case major == 6 && minor == 1:
		return "Windows 7"
	}
	return "Windows"
}

func unameRelease() string {
	major, minor, build := windowsVersion()
	return strconv.FormatUint(uint64(major), 10) + "." +
		strconv.FormatUint(uint64(minor), 10) + "." +
		strconv.FormatUint(uint64(build), 10)
}

func unameMachine() string {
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

func readUptime() float64 {
	r1, _, _ := procGetTickCount64.Call()
	return float64(r1) / 1000
}

func defaultDiskMount() string {
	if d := os.Getenv("SystemDrive"); d != "" {
		return d + `\`
	}
	return `C:\`
}

func platformDisk(mount string) (total, free uint64, ok bool) {
	if mount == "" {
		mount = defaultDiskMount()
	}
	path, err := syscall.UTF16PtrFromString(mount)
	if err != nil {
		return 0, 0, false
	}
	var avail, totalBytes, totalFree uint64
	r1, _, _ := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(path)),
		uintptr(unsafe.Pointer(&avail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 {
		return 0, 0, false
	}
	return totalBytes, totalFree, true
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func platformMemory() (total, avail, swapTotal, swapUsed uint64, ok bool) {
	st := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st)))
	if r1 == 0 {
		return 0, 0, 0, 0, false
	}
	total = st.TotalPhys
	avail = st.AvailPhys
	if st.TotalPageFile > st.TotalPhys {
		swapTotal = st.TotalPageFile - st.TotalPhys
	}
	if st.AvailPageFile > st.AvailPhys {
		swapUsed = st.AvailPageFile - st.AvailPhys
		if swapUsed > swapTotal {
			swapUsed = swapTotal
		}
	}
	return total, avail, swapTotal, swapUsed, true
}

func platformCPU() (model string, freq float64, threads, cores int) {
	model = os.Getenv("PROCESSOR_IDENTIFIER")
	threads = runtime.NumCPU()
	cores = threads
	if model == "" {
		model = "Unknown CPU"
	}
	return cleanCPUModel(model), 0, threads, cores
}

func platformShell() string {
	if os.Getenv("PSModulePath") != "" {
		return "PowerShell"
	}
	if com := os.Getenv("ComSpec"); com != "" {
		base := filepath.Base(com)
		base = strings.TrimSuffix(strings.ToLower(base), ".exe")
		return base
	}
	return ""
}

func platformLocale() string {
	var buf [85]uint16
	r1, _, _ := procGetUserDefaultLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r1 == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}
