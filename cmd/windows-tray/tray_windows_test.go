//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateUTF8(t *testing.T) {
	for n := 0; n < 130; n++ {
		s := truncateUTF8(strings.Repeat("入网失败：", 40), n)
		if !utf8.ValidString(s) || len(s) > n {
			t.Fatal(n, s)
		}
	}
}
func TestServiceProfileIsolation(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "sdwan-service.exe")
	cfg := filepath.Join(t.TempDir(), "agent.json")
	command := windows.ComposeCommandLine([]string{exe, "service", "--config", cfg})
	if !matchesService(command, exe, cfg) {
		t.Fatal(command)
	}
	if matchesService(command, exe, cfg+".other") || matchesService(command, exe+".other", cfg) {
		t.Fatal("accepted foreign service")
	}
}
func TestClientSingleInstance(t *testing.T) {
	dir := t.TempDir()
	a, err := acquireClientLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(a)
	b, err := acquireClientLock(dir)
	if err == nil {
		windows.CloseHandle(b)
		t.Fatal("duplicate instance")
	}
}
func TestControllerURL(t *testing.T) {
	for _, value := range []string{"javascript:alert(1)", "file:///x", "https://user:pass@example.com", "https://example.com?token=secret"} {
		if validateControllerURL(value) == nil {
			t.Fatal(value)
		}
	}
	if err := validateControllerURL("http://127.0.0.1:18181"); err != nil {
		t.Fatal(err)
	}
}
