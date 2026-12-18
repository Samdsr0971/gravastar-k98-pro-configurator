package main

import "testing"

func TestCompareVersions(t *testing.T) {
	if compareVersions("1.2.8", "1.2.8") != 0 {
		t.Fatal("equal versions")
	}
	if compareVersions("1.3.0", "1.2.8") <= 0 {
		t.Fatal("newer minor")
	}
	if compareVersions("1.2.7", "1.2.8") >= 0 {
		t.Fatal("older patch")
	}
}

func TestFindFirmwareVersion(t *testing.T) {
	if v := findFirmwareVersion(`{"firmwareVersion":"1.3.1","other":"9.9.9"}`); v != "1.3.1" {
		t.Fatalf("got %q", v)
	}
	if v := findFirmwareVersion(`no versions here`); v != "" {
		t.Fatalf("got %q", v)
	}
}

func TestFindAssetURLs(t *testing.T) {
	urls := findAssetURLs(`<script src="/k98pro-app/js/index.js"></script><link href="assets/app.css"><script src="https://evil.example/x.js"></script>`, officialK98ProURL)
	if len(urls) != 2 {
		t.Fatalf("urls=%v", urls)
	}
}
