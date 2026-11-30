package main

import "testing"

func TestShouldWritePIDFile(t *testing.T) {
	tests := []struct {
		name          string
		configEnabled bool
		inContainer   bool
		goos          string
		want          bool
	}{
		{name: "enabled on linux", configEnabled: true, goos: "linux", want: true},
		{name: "disabled by config", goos: "linux", want: false},
		{name: "container ignores enabled config", configEnabled: true, inContainer: true, goos: "linux", want: false},
		{name: "windows uses service manager", configEnabled: true, goos: "windows", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := shouldWritePIDFile(test.configEnabled, test.inContainer, test.goos); got != test.want {
				t.Fatalf("shouldWritePIDFile() = %v, want %v", got, test.want)
			}
		})
	}
}
