//go:build windows

package service

import "testing"

func TestWindowsCommandLineQuotesArguments(t *testing.T) {
	got := windowsCommandLine([]string{`C:\Program Files\shortner.exe`, `a"b`, `tail\\`})
	want := `"C:\Program Files\shortner.exe" "a\"b" tail\\`
	if got != want {
		t.Fatalf("windowsCommandLine() = %q, want %q", got, want)
	}
}

func TestQuoteWindowsArgTrailingBackslashes(t *testing.T) {
	if got, want := quoteWindowsArg("ends with space\\"), `"ends with space\\"`; got != want {
		t.Fatalf("quoteWindowsArg() = %q, want %q", got, want)
	}
}
