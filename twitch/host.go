package twitch

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

// NewHostRequest builds a conservative H.264/CPU negotiation request from the
// Restreamer host. It intentionally does not advertise an unverified GPU.
func NewHostRequest(streamKey string, width, height, fpsNumerator, fpsDenominator, maximumTracks uint32, maximumAggregateBitrate uint64) Request {
	if width == 0 { width = 1920 }
	if height == 0 { height = 1080 }
	if fpsNumerator == 0 { fpsNumerator = 60 }
	if fpsDenominator == 0 { fpsDenominator = 1 }
	if maximumTracks == 0 { maximumTracks = 5 }

	logical := runtime.GOMAXPROCS(0)
	if logical < 1 { logical = 1 }
	physical := logical

	total, free := hostMemory()
	cpuName := hostCPUName()
	distro, distroRelease := hostDistribution()
	kernelRelease := hostKernelRelease()
	kernelVersion := hostKernelVersion()
	systemVersion := "Linux " + kernelRelease + " " + kernelVersion
	if len(systemVersion) > 128 { systemVersion = systemVersion[:128] }
	bits := strconv.IntSize

	request := Request{
		Service: "IVS",
		SchemaVersion: SchemaVersion,
		Authentication: streamKey,
		Client: ClientInfo{
			Name: "restreamer",
			Version: "1.0.0",
			SupportedCodecs: []string{"h264"},
		},
		Capabilities: Capabilities{
			Client: ClientCapabilities{
				CanvasWidth: width, CanvasHeight: height,
				Width: width, Height: height,
				FPSNumerator: fpsNumerator, FPSDenominator: fpsDenominator,
				Name: "restreamer", Version: "1.0.0", VODTrackAudio: false,
			},
			CPU: CPU{PhysicalCores: int32(physical), LogicalCores: int32(logical), Name: &cpuName},
			Memory: Memory{Total: total, Free: free},
			System: System{
				Version: systemVersion,
				Name: distro,
				Release: distroRelease,
				Bits: bits,
				ARM: runtime.GOARCH == "arm" || runtime.GOARCH == "arm64",
			},
		},
		Preferences: Preferences{
			MaximumVideoTracks: &maximumTracks,
			VODTrackAudio: false,
			AudioSamplesPerSec: 48000,
			AudioChannels: 2,
			AudioMaxBufferingMS: 960,
			AudioFixedBuffering: false,
			Canvases: []Canvas{{
				Width: width, Height: height,
				CanvasWidth: width, CanvasHeight: height,
				Framerate: Framerate{Numerator: fpsNumerator, Denominator: fpsDenominator},
			}},
		},
	}
	if maximumAggregateBitrate > 0 {
		request.Preferences.MaximumAggregateBitrate = &maximumAggregateBitrate
	}
	return request
}

func hostMemory() (uint64, uint64) {
	// Linux hosts expose physical memory and available memory in /proc/meminfo.
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil { return 8 << 30, 4 << 30 }
	var total, available uint64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 { continue }
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil { continue }
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal": total = value * 1024
		case "MemAvailable": available = value * 1024
		}
	}
	if total == 0 { total = 8 << 30 }
	if available == 0 { available = total / 2 }
	if available > total { available = total }

	// Prefer the container's cgroup memory budget over host-wide RAM so Twitch
	// doesn't allocate an encoder ladder the container cannot sustain.
	for _, pair := range [][2]string{
		{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory.current"},
		{"/sys/fs/cgroup/memory/memory.limit_in_bytes", "/sys/fs/cgroup/memory/memory.usage_in_bytes"},
	} {
		limitData, limitErr := os.ReadFile(pair[0])
		usageData, usageErr := os.ReadFile(pair[1])
		if limitErr != nil || usageErr != nil { continue }
		limitText := strings.TrimSpace(string(limitData))
		if limitText == "" || limitText == "max" { continue }
		limit, limitErr := strconv.ParseUint(limitText, 10, 64)
		usage, usageErr := strconv.ParseUint(strings.TrimSpace(string(usageData)), 10, 64)
		if limitErr != nil || usageErr != nil || limit == 0 || limit > (1<<60) { continue }
		total = limit
		if usage >= limit { available = 0 } else { available = limit - usage }
		break
	}
	return total, available
}

func hostCPUName() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil { return runtime.GOARCH }
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Hardware") {
			if i := strings.IndexByte(line, ':'); i >= 0 {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return runtime.GOARCH
}

func hostKernelRelease() string {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil { return runtime.Version() }
	return strings.TrimSpace(string(data))
}


func hostDistribution() (string, string) {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil { return "Linux-based distribution", "unknown" }
	values := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 { continue }
		values[parts[0]] = strings.Trim(strings.TrimSpace(parts[1]), "\"'")
	}
	name := values["NAME"]
	if name == "" { name = "Linux-based distribution" }
	release := values["VERSION_ID"]
	if release == "" { release = "unknown" }
	return name, release
}

func hostKernelVersion() string {
	data, err := os.ReadFile("/proc/version")
	if err != nil { return "" }
	return strings.TrimSpace(string(data))
}
