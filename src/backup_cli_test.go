package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/apimgr/shortner/src/service"
)

type fakeRestoreService struct {
	status service.Status
}

func TestPrintRestoreCompletion(t *testing.T) {
	for _, tc := range []struct {
		name             string
		token            string
		serviceInstalled bool
		want             []string
		avoid            []string
	}{
		{name: "new token and installed service", token: "generated-test-token", serviceInstalled: true, want: []string{"New operator token (shown once): generated-test-token", "shortner --service start"}},
		{name: "existing token is never disclosed", serviceInstalled: true, want: []string{"shortner --service start"}, avoid: []string{"operator token"}},
		{name: "no installed service is reported", token: "generated-test-token", want: []string{"generated-test-token", "No installed service was detected"}, avoid: []string{"--service start"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := printRestoreCompletion(&out, "shortner", tc.token, tc.serviceInstalled); err != nil {
				t.Fatalf("printRestoreCompletion() error = %v", err)
			}
			got := out.String()
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("output %q does not contain %q", got, want)
				}
			}
			for _, avoid := range tc.avoid {
				if strings.Contains(got, avoid) {
					t.Errorf("output %q unexpectedly contains %q", got, avoid)
				}
			}
		})
	}
}

func (f *fakeRestoreService) Status() service.Status { return f.status }

func TestRequireStoppedService(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  service.Status
		wantErr bool
	}{
		{name: "running service is rejected", status: service.Status{Installed: true, State: "running"}, wantErr: true},
		{name: "stopped service is accepted", status: service.Status{Installed: true, State: "stopped"}},
		{name: "missing service is accepted", status: service.Status{State: "stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := requireStoppedService(&fakeRestoreService{status: tc.status})
			if (err != nil) != tc.wantErr {
				t.Fatalf("requireStoppedService() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
