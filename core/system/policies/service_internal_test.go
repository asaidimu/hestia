package policies

import (
	"testing"
)

func TestParseRateLimit(t *testing.T) {
	tests := []struct {
		name    string
		body    map[string]any
		present bool
		enabled bool
	}{
		{
			name:    "absent leaves the stored limit untouched",
			body:    map[string]any{},
			present: false,
		},
		{
			name:    "null disables",
			body:    map[string]any{"rateLimit": nil},
			present: true,
			enabled: false,
		},
		{
			name: "enabled false disables",
			body: map[string]any{"rateLimit": map[string]any{
				"enabled":  false,
				"capacity": float64(10),
			}},
			present: true,
			enabled: false,
		},
		{
			name: "explicit enabled true carries the config",
			body: map[string]any{"rateLimit": map[string]any{
				"enabled":  true,
				"identity": "user",
				"capacity": float64(10),
				"refill":   float64(2),
				"period":   float64(60),
			}},
			present: true,
			enabled: true,
		},
		{
			name: "partial edit defaults to enabled",
			body: map[string]any{"rateLimit": map[string]any{
				"capacity": float64(25),
			}},
			present: true,
			enabled: true,
		},
		{
			name:    "malformed value is ignored",
			body:    map[string]any{"rateLimit": "nope"},
			present: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, present, err := parseRateLimit(tt.body)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if present != tt.present {
				t.Fatalf("present = %v, want %v", present, tt.present)
			}
			if !present {
				if got != nil {
					t.Fatalf("policy = %#v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("policy = nil, want a config")
			}
			if got.Enabled != tt.enabled {
				t.Errorf("Enabled = %v, want %v", got.Enabled, tt.enabled)
			}
		})
	}
}

func TestParseRateLimitValues(t *testing.T) {
	got, present, err := parseRateLimit(map[string]any{"rateLimit": map[string]any{
		"identity": "ip",
		"capacity": float64(30),
		"refill":   float64(5),
		"period":   float64(120),
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !present || got == nil {
		t.Fatal("parseRateLimit did not return a config")
	}
	if got.Identity != "ip" || got.Capacity != 30 || got.Refill != 5 || got.Period != 120 {
		t.Errorf("parsed = %#v", got)
	}
}

func TestParseThrottle(t *testing.T) {
	if _, present, err := parseThrottle(map[string]any{}); present || err != nil {
		t.Error("absent throttle reported as present or errored")
	}

	got, present, err := parseThrottle(map[string]any{"throttle": nil})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !present || got == nil {
		t.Fatal("null throttle should be an explicit neutralise")
	}
	if got.Limit != 0 || got.Window != 0 {
		t.Errorf("null throttle = %#v, want zero limit/window", got)
	}

	got, present, err = parseThrottle(map[string]any{"throttle": map[string]any{
		"limit":  float64(5),
		"window": float64(60),
		"action": map[string]any{"message": "slow down"},
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !present || got == nil {
		t.Fatal("throttle payload not parsed")
	}
	if got.Limit != 5 || got.Window != 60 || got.Action == nil || got.Action.Message != "slow down" {
		t.Errorf("parsed throttle = %#v", got)
	}
}

func TestParseRateLimitRejectsUnknownIdentity(t *testing.T) {
	_, present, err := parseRateLimit(map[string]any{"rateLimit": map[string]any{
		"identity": "apikeys", // typo of apikey
		"capacity": float64(10),
	}})
	if !present {
		t.Fatal("present config not reported")
	}
	if err == nil {
		t.Fatal("unknown identity must be rejected, not silently treated as global")
	}
}

func TestParseRateLimitDefaultsEmptyIdentityToGlobal(t *testing.T) {
	got, present, err := parseRateLimit(map[string]any{"rateLimit": map[string]any{
		"capacity": float64(10),
	}})
	if err != nil || !present || got == nil {
		t.Fatalf("unexpected result: got=%#v present=%v err=%v", got, present, err)
	}
	if got.Identity != "global" {
		t.Errorf("Identity = %q, want global", got.Identity)
	}
}

func TestParseThrottleRejectsUnknownIdentity(t *testing.T) {
	_, present, err := parseThrottle(map[string]any{"throttle": map[string]any{
		"identity": "session",
		"limit":    float64(5),
		"window":   float64(60),
	}})
	if !present {
		t.Fatal("present throttle not reported")
	}
	if err == nil {
		t.Fatal("unknown throttle identity must be rejected")
	}
}
