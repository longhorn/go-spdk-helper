package client

import (
	"testing"

	spdktypes "github.com/longhorn/go-spdk-helper/pkg/spdk/types"
)

func TestDetectAddressFamily(t *testing.T) {
	testCases := []struct {
		name     string
		ip       string
		expected spdktypes.NvmeAddressFamily
	}{
		{"IPv4", "192.168.1.1", spdktypes.NvmeAddressFamilyIPv4},
		{"IPv6", "fd00::1", spdktypes.NvmeAddressFamilyIPv6},
		{"bracketed IPv6", "[fd00::1]", spdktypes.NvmeAddressFamilyIPv6},
		{"IPv6 loopback", "::1", spdktypes.NvmeAddressFamilyIPv6},
		{"empty", "", spdktypes.NvmeAddressFamilyIPv4},
		{"malformed", "not-an-ip", spdktypes.NvmeAddressFamilyIPv4},
		{"IPv4-mapped v6", "::ffff:10.0.0.1", spdktypes.NvmeAddressFamilyIPv4},
		{"bracketed IPv4-mapped v6", "[::ffff:10.0.0.1]", spdktypes.NvmeAddressFamilyIPv4},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectAddressFamily(tc.ip)
			if got != tc.expected {
				t.Errorf("DetectAddressFamily(%q) = %q, want %q", tc.ip, got, tc.expected)
			}
		})
	}
}

func TestCalculatePerPollGroupIobufCacheSize(t *testing.T) {
	testCases := []struct {
		name           string
		small, large   uint64
		pollGroupCount int
		transportCount int
		wantOK         bool
		wantSmall      uint32
		wantLarge      uint32
	}{
		{"one transport uses the SPDK default", 8192, 1024, 8, 1, false, 0, 0},
		{"zero transports use the SPDK default", 8192, 1024, 8, 0, false, 0, 0},
		{"two transports with default pools and 8 poll groups", 8192, 1024, 8, 2, true, 256, 32},
		{"two transports with default pools and 2 poll groups", 8192, 1024, 2, 2, true, 1024, 128},
		{"two transports with larger pools", 32768, 4096, 8, 2, true, 1024, 128},
		{"three transports", 8192, 1024, 8, 3, true, 170, 21},
		{"unknown poll group count", 8192, 1024, 0, 2, true, 2048, 256},
		{"tiny pools never go to zero", 16, 2, 8, 2, true, 1, 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			small, large, ok := calculatePerPollGroupIobufCacheSize(&spdktypes.IobufOptions{SmallPoolCount: tc.small, LargePoolCount: tc.large}, tc.pollGroupCount, tc.transportCount)
			if ok != tc.wantOK || small != tc.wantSmall || large != tc.wantLarge {
				t.Errorf("calculatePerPollGroupIobufCacheSize(%v/%v, %v, %v) = %v/%v/%v, want %v/%v/%v",
					tc.small, tc.large, tc.pollGroupCount, tc.transportCount, small, large, ok, tc.wantSmall, tc.wantLarge, tc.wantOK)
			}
		})
	}
}

func TestSetEnabledNvmfTransportCount(t *testing.T) {
	defer SetEnabledNvmfTransportCount(1)
	for _, tc := range []struct{ in, want int }{{2, 2}, {1, 1}, {0, 1}, {-3, 1}} {
		SetEnabledNvmfTransportCount(tc.in)
		if got := GetEnabledNvmfTransportCount(); got != tc.want {
			t.Errorf("SetEnabledNvmfTransportCount(%v): got %v, want %v", tc.in, got, tc.want)
		}
	}
}
