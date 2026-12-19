package sysinfo

import (
	"strings"
	"testing"
)

func TestFormatHelpers(t *testing.T) {
	if HumanBytes(1024) != "1.0 KiB" || HumanBytes(7_941_388*1024) != "7.6 GiB" {
		t.Errorf("HumanBytes unexpected: %s %s", HumanBytes(1024), HumanBytes(7_941_388*1024))
	}
	if got := UptimeLong(3661 + 3600); got != "2 hours, 1 min" {
		t.Errorf("UptimeLong = %q", got)
	}
	if got := UptimeLong(125); got != "2 mins, 5 secs" {
		t.Errorf("UptimeLong = %q", got)
	}
	if got := UptimeShort(3*3600 + 12*60); got != "3h 12m" {
		t.Errorf("UptimeShort = %q", got)
	}
	if FormatClock(83.4) != "01:23" || FormatClock(3723) != "1:02:03" {
		t.Errorf("FormatClock unexpected")
	}
	if Pct(1, 4) != 25 || Pct(5, 0) != 0 {
		t.Errorf("Pct unexpected")
	}
}

func TestCollect(t *testing.T) {
	info := Collect()
	if info.User == "" || info.Hostname == "" || info.Distro == "" || info.Kernel == "" {
		t.Fatalf("missing core fields: %+v", info)
	}
	if info.MemTotal == 0 || info.CPUThreads == 0 {
		t.Errorf("memory/CPU info missing: %+v", info)
	}
	if info.CPUModel == "" || strings.Contains(info.CPUModel, "(R)") {
		t.Errorf("CPU model not cleaned: %q", info.CPUModel)
	}
	info.RefreshDynamic(NewCPUSampler())
	if info.DiskTotal == 0 {
		t.Errorf("disk total missing")
	}
}

func TestCleanHelpers(t *testing.T) {
	if got := cleanPCIVendor("Intel Corporation"); got != "Intel" {
		t.Errorf("vendor = %q", got)
	}
	if got := cleanPCIVendor("Advanced Micro Devices, Inc. [AMD/ATI]"); got != "AMD" {
		t.Errorf("vendor = %q", got)
	}
	if got := cleanCPUModel("Intel(R) Core(TM) i3-3220 CPU @ 3.30GHz"); got != "Intel Core i3-3220 @ 3.30GHz" {
		t.Errorf("cpu model = %q", got)
	}
	fields := quotedFields(`00:02.0 "VGA compatible controller" "Intel Corporation" "Graphics" -r09`)
	if len(fields) != 5 || fields[1] != "VGA compatible controller" || fields[3] != "Graphics" {
		t.Errorf("quotedFields = %#v", fields)
	}
}
