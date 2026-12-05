package abstract

import "testing"

func TestParseIdentityStyle(t *testing.T) {
	tests := map[string]IdentityStyle{
		"":             IdentityStyleRemote,
		"remote":       IdentityStyleRemote,
		"LOCAL_OPEN":   IdentityStyleLocalOpen,
		"local-open":   IdentityStyleLocalOpen,
		"open":         IdentityStyleLocalOpen,
		"local auth":   IdentityStyleLocalAuth,
		"auth":         IdentityStyleLocalAuth,
		"local_switch": IdentityStyleLocalSwitch,
		"switch":       IdentityStyleLocalSwitch,
	}

	for input, want := range tests {
		got, err := ParseIdentityStyle(input)
		if err != nil {
			t.Fatalf("ParseIdentityStyle(%q): %v", input, err)
		}
		if got != want {
			t.Fatalf("ParseIdentityStyle(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseIdentityStyleRejectsUnknown(t *testing.T) {
	if _, err := ParseIdentityStyle("multiuser"); err == nil {
		t.Fatal("unknown identity style must be rejected")
	}
}

func TestIdentityStyleEffective(t *testing.T) {
	if got := IdentityStyle("").Effective(RunModeLocal); got != IdentityStyleLocalOpen {
		t.Fatalf("empty style in local mode = %q, want local_open", got)
	}
	if got := IdentityStyle("").Effective(RunModeRemote); got != IdentityStyleRemote {
		t.Fatalf("empty style in remote mode = %q, want remote", got)
	}
	if got := IdentityStyleLocalAuth.Effective(RunModeRemote); got != IdentityStyleLocalAuth {
		t.Fatalf("explicit style must not be rewritten by mode, got %q", got)
	}
	if got := IdentityStyle("").Effective(""); got != IdentityStyleRemote {
		t.Fatalf("empty style with empty mode = %q, want remote", got)
	}
}

func TestIdentityStyleImpliedRunMode(t *testing.T) {
	if got := IdentityStyle("").ImpliedRunMode(); got != "" {
		t.Fatalf("unspecified style must not imply a mode, got %q", got)
	}
	if got := IdentityStyleRemote.ImpliedRunMode(); got != RunModeRemote {
		t.Fatalf("remote implied mode = %q, want remote", got)
	}
	for _, style := range []IdentityStyle{IdentityStyleLocalOpen, IdentityStyleLocalAuth, IdentityStyleLocalSwitch} {
		if got := style.ImpliedRunMode(); got != RunModeLocal {
			t.Fatalf("%q implied mode = %q, want local", style, got)
		}
	}
}

func TestIdentityStylePredicates(t *testing.T) {
	tests := []struct {
		style           IdentityStyle
		local           bool
		implicit        bool
		requiresLogin   bool
		requiresSess    bool
		allowsSwitching bool
	}{
		{IdentityStyleRemote, false, false, true, false, false},
		{IdentityStyleLocalOpen, true, true, false, false, false},
		{IdentityStyleLocalAuth, true, false, true, true, false},
		{IdentityStyleLocalSwitch, true, false, true, true, true},
	}

	for _, tc := range tests {
		if got := tc.style.IsLocal(); got != tc.local {
			t.Errorf("%q IsLocal = %v, want %v", tc.style, got, tc.local)
		}
		if got := tc.style.IsRemote(); got == tc.local {
			t.Errorf("%q IsRemote = %v", tc.style, got)
		}
		if got := tc.style.AllowsImplicitIdentity(); got != tc.implicit {
			t.Errorf("%q AllowsImplicitIdentity = %v, want %v", tc.style, got, tc.implicit)
		}
		if got := tc.style.RequiresLogin(); got != tc.requiresLogin {
			t.Errorf("%q RequiresLogin = %v, want %v", tc.style, got, tc.requiresLogin)
		}
		if got := tc.style.RequiresSession(); got != tc.requiresSess {
			t.Errorf("%q RequiresSession = %v, want %v", tc.style, got, tc.requiresSess)
		}
		if got := tc.style.AllowsUserSwitch(); got != tc.allowsSwitching {
			t.Errorf("%q AllowsUserSwitch = %v, want %v", tc.style, got, tc.allowsSwitching)
		}
	}
}

func TestIdentityStyleValidateForMode(t *testing.T) {
	if err := IdentityStyleLocalAuth.ValidateForMode(RunModeLocal); err != nil {
		t.Fatalf("local_auth in local mode should be valid: %v", err)
	}
	if err := IdentityStyleRemote.ValidateForMode(RunModeRemote); err != nil {
		t.Fatalf("remote in remote mode should be valid: %v", err)
	}
	if err := IdentityStyleLocalOpen.ValidateForMode(RunModeRemote); err == nil {
		t.Fatal("local_open in remote mode must be rejected")
	}
	if err := IdentityStyleRemote.ValidateForMode(RunModeLocal); err == nil {
		t.Fatal("remote in local mode must be rejected")
	}
	if err := IdentityStyle("bogus").ValidateForMode(RunModeLocal); err == nil {
		t.Fatal("unknown style must be rejected")
	}
}
