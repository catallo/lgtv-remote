package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestResolveBluetoothTarget(t *testing.T) {
	cfg := Config{BluetoothAliases: map[string]string{
		"airpods": "70:AE:2A:E6:E2:B6",
		"bose":    "e4:58:bc:3a:ae:79",
	}}

	for input, want := range map[string]string{
		"AirPods":           "70:ae:2a:e6:e2:b6",
		"BOSE":              "e4:58:bc:3a:ae:79",
		"14:3F:A6:FE:2A:06": "14:3f:a6:fe:2a:06",
	} {
		got, err := resolveBluetoothTarget(input, cfg)
		if err != nil {
			t.Fatalf("resolveBluetoothTarget(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("resolveBluetoothTarget(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestResolveBluetoothTargetRejectsUnknown(t *testing.T) {
	if _, err := resolveBluetoothTarget("unknown", Config{}); err == nil {
		t.Fatal("expected unknown alias error")
	}
}

func TestResolveBluetoothTargetRejectsInvalidConfiguredAddress(t *testing.T) {
	cfg := Config{BluetoothAliases: map[string]string{"broken": "not-a-mac"}}
	if _, err := resolveBluetoothTarget("broken", cfg); err == nil {
		t.Fatal("expected invalid configured address error")
	}
}

func TestExtractJSONObject(t *testing.T) {
	input := []byte("banner\r\n{\r\n  \"returnValue\": true\r\n}\r\n")
	raw, err := extractJSONObject(input)
	if err != nil {
		t.Fatalf("extractJSONObject: %v", err)
	}
	var response map[string]bool
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !response["returnValue"] {
		t.Fatal("returnValue is false")
	}
}

func TestShellQuote(t *testing.T) {
	got := shellQuote("a'b")
	want := "\x27a\x27\\\x27\x27b\x27"
	if got != want {
		t.Errorf("shellQuote = %q, want %q", got, want)
	}
}

func TestRequireLunaSuccess(t *testing.T) {
	if err := requireLunaSuccess(json.RawMessage(`{"returnValue":true}`), "test"); err != nil {
		t.Fatalf("success response rejected: %v", err)
	}
	if err := requireLunaSuccess(json.RawMessage(`{"returnValue":false,"errorCode":42,"errorText":"nope"}`), "test"); err == nil {
		t.Fatal("failed Luna response accepted")
	}
}

func TestBluetoothTimingConstants(t *testing.T) {
	if bluetoothSettleTimeout < 20*time.Second {
		t.Fatalf("settle timeout too short: %s", bluetoothSettleTimeout)
	}
	if bluetoothPollInterval <= 0 {
		t.Fatal("poll interval must be positive")
	}
}
