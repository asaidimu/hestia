package abstract

import "testing"

func TestRunModeDefaultsToRemote(t *testing.T) {
	var m RunMode
	if m.String() != string(RunModeRemote) {
		t.Fatalf("zero RunMode = %q, want remote", m.String())
	}
	if m.IsLocal() {
		t.Fatal("zero RunMode must not be local")
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("zero RunMode must validate: %v", err)
	}
}

func TestParseRunMode(t *testing.T) {
	tests := []struct {
		in      string
		want    RunMode
		wantErr bool
	}{
		{in: "", want: RunModeRemote},
		{in: "remote", want: RunModeRemote},
		{in: "LOCAL", want: RunModeLocal},
		{in: " local ", want: RunModeLocal},
		{in: "invalid", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseRunMode(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Fatalf("ParseRunMode(%q) = %q, want error", tt.in, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseRunMode(%q): %v", tt.in, err)
		}
		if got != tt.want {
			t.Fatalf("ParseRunMode(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
