package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestModernScreen(t *testing.T) {
	for _, tc := range []struct {
		name      string
		on        bool
		reply     SSAPResponse
		wantError string
	}{
		{"on", true, SSAPResponse{Type: "response", Payload: json.RawMessage(`{"returnValue":true}`)}, ""},
		{"off", false, SSAPResponse{Type: "response", Payload: json.RawMessage(`{"returnValue":true}`)}, ""},
		{"permission", false, SSAPResponse{Type: "error", Error: "403 Forbidden"}, "403 Forbidden"},
		{"unrelated 404", true, SSAPResponse{Type: "error", Error: "404 resource missing"}, "404 resource missing"},
		{"legacy code", true, SSAPResponse{Type: "error", Error: "500 Application error", Payload: json.RawMessage(`{"returnValue":false,"errorCode":"POWER_ERROR_0005"}`)}, "POWER_ERROR_0005"},
		{"negative response", false, SSAPResponse{Type: "response", Payload: json.RawMessage(`{"returnValue":false}`)}, "false"},
		{"transport", true, SSAPResponse{}, "connection lost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			err := setScreen(func(uri string, payload any) (*SSAPResponse, error) {
				calls++
				want := "ssap://com.webos.service.tvpower/power/turnOffScreen"
				if tc.on {
					want = "ssap://com.webos.service.tvpower/power/turnOnScreen"
				}
				if uri != want || payload != nil || calls != 1 {
					t.Fatalf("unexpected request %s %v", uri, payload)
				}
				if tc.reply.Type == "" {
					return nil, errors.New("connection lost")
				}
				return &tc.reply, nil
			}, tc.on)
			if calls != 1 || (err == nil) != (tc.wantError == "") || (err != nil && !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("calls=%d err=%v, want one call and error containing %q", calls, err, tc.wantError)
			}
		})
	}
}

func TestLegacyScreenFallback(t *testing.T) {
	missing := &SSAPResponse{Type: "error", Error: "404 no such service or method", Payload: json.RawMessage(`{}`)}
	response := func(payload string) *SSAPResponse {
		return &SSAPResponse{Type: "response", Payload: json.RawMessage(payload)}
	}
	tvError := func(code string) *SSAPResponse {
		return &SSAPResponse{Type: "error", Error: "500 Application error", Payload: json.RawMessage(`{"returnValue":false,"errorCode":"` + code + `"}`)}
	}
	legacy := tvError("POWER_ERROR_0005")
	active := response(`{"returnValue":true,"state":"Active"}`)
	off := response(`{"returnValue":true,"state":"Screen Off"}`)
	for _, tc := range []struct {
		name            string
		on              bool
		command, status *SSAPResponse
		success         bool
	}{
		{"both missing", false, missing, nil, false},
		{"normal off", false, response(`{"returnValue":true}`), nil, true},
		{"normal on", true, response(`{"returnValue":true}`), nil, true},
		{"confirmed off", false, legacy, off, true},
		{"confirmed on", true, legacy, active, true},
		{"still off", true, legacy, off, false},
		{"still on", false, legacy, active, false},
		{"unknown", false, legacy, response(`{"returnValue":true,"state":"Standby"}`), false},
		{"transition", true, legacy, response(`{"returnValue":true,"state":"Active","processing":"Power Off"}`), false},
		{"failed status", true, legacy, response(`{"returnValue":false,"state":"Active"}`), false},
		{"missing status", true, legacy, response(`{}`), false},
		{"invalid status", false, legacy, response(`{`), false},
		{"status error", true, legacy, legacy, false},
		{"timeout", true, legacy, nil, false},
		{"other code", true, tvError("POWER_ERROR_00050"), nil, false},
		{"other error", false, &SSAPResponse{Type: "error", Error: "403 Forbidden", Payload: legacy.Payload}, nil, false},
		{"negative response", true, response(string(legacy.Payload)), nil, false},
		{"transport failure", false, nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			exchange := func(uri string, payload any) (*SSAPResponse, error) {
				calls++
				if calls == 1 {
					want := "ssap://com.webos.service.tvpower/power/turnOffScreen"
					if tc.on {
						want = "ssap://com.webos.service.tvpower/power/turnOnScreen"
					}
					if uri != want || payload != nil {
						t.Fatalf("unexpected modern command %s %v", uri, payload)
					}
					return missing, nil
				}
				if calls == 2 {
					want := "ssap://com.webos.service.tv.power/turnOffScreen"
					if tc.on {
						want = "ssap://com.webos.service.tv.power/turnOnScreen"
					}
					raw, _ := json.Marshal(payload)
					if uri != want || string(raw) != `{"standbyMode":"active"}` {
						t.Fatalf("unexpected command %s %s", uri, raw)
					}
					if tc.command == nil {
						return nil, errors.New("connection lost")
					}
					return tc.command, nil
				}
				if calls != 3 || uri != "ssap://com.webos.service.tvpower/power/getPowerState" || payload != nil {
					t.Fatalf("unexpected request %s %v", uri, payload)
				}
				if tc.status == nil {
					return nil, errors.New("timeout")
				}
				return tc.status, nil
			}
			err := setScreen(exchange, tc.on)
			wantCalls := 2
			if tc.command == legacy {
				wantCalls = 3
			}
			if calls != wantCalls || (err == nil) != tc.success {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			if tc.command == legacy && err != nil && !strings.Contains(err.Error(), "POWER_ERROR_0005") {
				t.Errorf("lost original error: %v", err)
			}
		})
	}
}
