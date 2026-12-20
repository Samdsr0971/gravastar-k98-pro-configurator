package main

import (
	"regexp"
	"strconv"
	"strings"
)

// Online firmware check helpers (pure, unit-tested). The checker in
// update_windows.go fetches the public GravaStar K98 Pro page and its
// public JS assets (no login) and looks for a firmware version near
// firmware/version keywords. Nothing is flashed; the Update button
// only opens the official page, exactly like the web driver.

const officialK98ProURL = "https://support.gravastar.com/k98pro"

var (
	versionRe      = regexp.MustCompile(`\b(\d{1,2})\.(\d{1,2})\.(\d{1,2})\b`)
	assetRe        = regexp.MustCompile(`(?:src|href)="([^"]+\.(?:js|css))"`)
	firmwareNearRe = regexp.MustCompile(`(?i)(firmware|latestversion|latest_version|fwversion|fw_version|version)[^0-9]{0,40}(\d{1,2}\.\d{1,2}\.\d{1,2})`)
)

// compareVersions returns -1, 0 or 1 for dotted numeric versions.
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
	}
	return 0
}

// findFirmwareVersion extracts the highest plausible firmware version
// mentioned near a firmware/version keyword in page/asset text.
// Versions far outside the K98 Pro range (major > 9) are ignored.
func findFirmwareVersion(text string) string {
	best := ""
	for _, m := range firmwareNearRe.FindAllStringSubmatch(text, -1) {
		v := m[2]
		major, _ := strconv.Atoi(strings.Split(v, ".")[0])
		if major < 1 || major > 9 {
			continue
		}
		if best == "" || compareVersions(v, best) > 0 {
			best = v
		}
	}
	return best
}

// findAssetURLs returns same-site JS/CSS asset paths referenced by an
// HTML shell, resolved against the page URL.
func findAssetURLs(html, base string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range assetRe.FindAllStringSubmatch(html, -1) {
		u := m[1]
		switch {
		case strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://"):
			if !strings.HasPrefix(u, "https://support.gravastar.com/") {
				continue
			}
		case strings.HasPrefix(u, "/"):
			u = "https://support.gravastar.com" + u
		default:
			u = strings.TrimSuffix(base, "/") + "/" + u
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
		if len(out) >= 24 {
			break
		}
	}
	return out
}

// Firmware download helpers (v1.2): find the official updater file
// URL published on the official page/assets and validate the zip.
var firmwareFileRe = regexp.MustCompile(`https://[^\s"'<>]+\.(?:zip|exe)(?:\?[^\s"'<>]*)?`)

// parseFirmwareURL returns the first official-host firmware/updater
// download URL in text, preferring names mentioning firmware/update.
func parseFirmwareURL(text string) string {
	best := ""
	for _, u := range firmwareFileRe.FindAllString(text, -1) {
		lu := strings.ToLower(u)
		if !strings.Contains(lu, "gravastar") && !strings.Contains(lu, "amazonaws") && !strings.Contains(lu, "cloudfront") {
			continue
		}
		if strings.Contains(lu, "firmware") || strings.Contains(lu, "update") || strings.Contains(lu, "k98") {
			return u
		}
		if best == "" {
			best = u
		}
	}
	return best
}

// validFirmwareZip reports whether data looks like a zip archive.
func validFirmwareZip(data []byte) bool {
	return len(data) > 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4
}
