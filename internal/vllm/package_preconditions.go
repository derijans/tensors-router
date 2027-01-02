package vllm

import "fmt"

const installSpaceMarginPercent = 10

type AvailableSpace func(directory string) (available int64, known bool, err error)

func packageBlockedReason(profile Profile, detection Detection) string {
	if !profile.installsPackages() {
		return ""
	}
	if profile.packages.BlockedReason != "" {
		return profile.packages.BlockedReason
	}
	host := detection.Host
	required := minimumGlibcByProfile[profile.ID]
	if host.Glibc.known() && host.Glibc.olderThan(required) {
		return fmt.Sprintf("needs glibc %s or newer, this system has %s", required, host.Glibc)
	}
	if profile.packages.Device != "cpu" {
		return ""
	}
	if host.NUMALibraryMissing {
		return "needs libnuma.so.1; install the package libnuma1 (Debian, Ubuntu) or numactl-libs (Fedora, RHEL)"
	}
	if host.VectorInstructionsMissing {
		return "needs a processor with AVX2 or AVX-512"
	}
	if host.CXXCompilerMissing {
		return "needs g++, because vLLM compiles code on the CPU when it loads a model; install the package g++ (Debian, Ubuntu) or gcc-c++ (Fedora, RHEL)"
	}
	return ""
}

func (manager *Manager) checkInstallSpace(profile Profile) error {
	if !profile.installsPackages() {
		return nil
	}
	available, err := manager.availableInstallSpace()
	if err != nil {
		return err
	}
	needed := profile.packages.Footprint.neededSpace()
	if available != nil && *available < needed {
		return fmt.Errorf("not enough free space for vLLM %s: needs about %s in %s, %s is free", profile.ID, gigabytes(needed), manager.dataDir, gigabytes(*available))
	}
	return nil
}

func (footprint packageFootprint) neededSpace() int64 {
	return footprint.InstalledBytes + footprint.InstalledBytes/100*installSpaceMarginPercent
}

func gigabytes(bytes int64) string {
	return fmt.Sprintf("%.1f GB", float64(bytes)/1e9)
}
