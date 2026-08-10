package main

import (
	"encoding/json"
	"testing"
)

func TestParseUID(t *testing.T) {
	for _, input := range []string{"0\n", "0\r\n", "banner\r\n0\r\n"} {
		uid, err := parseUID(input)
		if err != nil {
			t.Fatalf("parseUID(%q): %v", input, err)
		}
		if uid != 0 {
			t.Errorf("parseUID(%q) = %d, want 0", input, uid)
		}
	}
}

func TestParseUIDRejectsText(t *testing.T) {
	if _, err := parseUID("not rooted\n"); err == nil {
		t.Fatal("expected numeric uid error")
	}
}

func TestParseRootServiceUID(t *testing.T) {
	raw := json.RawMessage(`{"returnValue":true,"stdoutString":"0\n","stderrString":""}`)
	uid, err := parseRootServiceUID(raw)
	if err != nil {
		t.Fatalf("parseRootServiceUID: %v", err)
	}
	if uid != 0 {
		t.Errorf("uid = %d, want 0", uid)
	}
}

func TestParseRootServiceUIDRejectsFailure(t *testing.T) {
	raw := json.RawMessage(`{"returnValue":false,"stderrString":"denied"}`)
	if _, err := parseRootServiceUID(raw); err == nil {
		t.Fatal("expected service failure")
	}
}
