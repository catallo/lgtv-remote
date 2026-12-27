package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSetSoundOutput(t *testing.T) {
	type reply struct {
		resp *SSAPResponse
		err  error
	}
	ok := reply{resp: &SSAPResponse{Type: "response", Payload: json.RawMessage(`{"returnValue":true}`)}}
	rejected := reply{resp: &SSAPResponse{Type: "error", Error: "500 Application error", Payload: json.RawMessage(`{"returnValue":false,"errorText":"unsupported output"}`)}}
	denied := reply{resp: &SSAPResponse{Type: "error", Error: "403 Forbidden", Payload: json.RawMessage(`{"errorText":"access denied"}`)}}
	transport := reply{err: errors.New("reading response: timeout")}
	tests := []struct {
		name, input string
		outputs     []string
		replies     []reply
		wantErrors  []string
	}{
		{"modern", "optical", []string{"external_optical"}, []reply{ok}, nil},
		{"legacy", "optical", []string{"external_optical", "soundbar"}, []reply{rejected, ok}, nil},
		{"mixed case", "Optical", []string{"external_optical", "soundbar"}, []reply{rejected, ok}, nil},
		{"transport", "optical", []string{"external_optical"}, []reply{transport}, []string{"timeout"}},
		{"pairing", "optical", []string{"external_optical"}, []reply{{err: errors.New("registration failed: 500 Application error")}}, []string{"registration failed"}},
		{"unrelated", "optical", []string{"external_optical"}, []reply{denied}, []string{"403 Forbidden"}},
		{"different 500", "optical", []string{"external_optical"}, []reply{{resp: &SSAPResponse{Type: "error", Error: "500 Application error: busy"}}}, []string{"busy"}},
		{"both rejected", "optical", []string{"external_optical", "soundbar"}, []reply{rejected, rejected}, []string{"external_optical", "soundbar", "500 Application error"}},
		{"fallback denied", "optical", []string{"external_optical", "soundbar"}, []reply{rejected, denied}, []string{"external_optical", "500 Application error", "unsupported output", "soundbar", "403 Forbidden"}},
		{"fallback timeout", "optical", []string{"external_optical", "soundbar"}, []reply{rejected, transport}, []string{"external_optical", "500 Application error", "soundbar", "timeout"}},
		{"ARC primary", "arc", []string{"external_arc"}, []reply{ok}, nil},
		{"ARC fallback", "arc", []string{"external_arc", "external_speaker"}, []reply{rejected, ok}, nil},
		{"ARC mixed case", "Arc", []string{"external_arc", "external_speaker"}, []reply{rejected, ok}, nil},
		{"HDMI ARC", "hdmi_arc", []string{"external_arc", "external_speaker"}, []reply{rejected, ok}, nil},
		{"eARC", "earc", []string{"external_arc", "external_speaker"}, []reply{rejected, ok}, nil},
		{"ARC transport", "arc", []string{"external_arc"}, []reply{transport}, []string{"timeout"}},
		{"ARC pairing", "arc", []string{"external_arc"}, []reply{{err: errors.New("registration failed: 500 Application error")}}, []string{"registration failed"}},
		{"ARC unrelated", "arc", []string{"external_arc"}, []reply{denied}, []string{"403 Forbidden", "access denied"}},
		{"ARC different 500", "arc", []string{"external_arc"}, []reply{{resp: &SSAPResponse{Type: "error", Error: "500 Application error: busy"}}}, []string{"busy"}},
		{"ARC both rejected", "arc", []string{"external_arc", "external_speaker"}, []reply{rejected, rejected}, []string{"external_arc", "external_speaker", "500 Application error"}},
		{"ARC fallback denied", "arc", []string{"external_arc", "external_speaker"}, []reply{rejected, denied}, []string{"external_arc", "500 Application error", "unsupported output", "external_speaker", "403 Forbidden", "access denied"}},
		{"ARC fallback timeout", "arc", []string{"external_arc", "external_speaker"}, []reply{rejected, transport}, []string{"external_arc", "unsupported output", "external_speaker", "timeout"}},
		{"raw ARC", "external_arc", []string{"external_arc"}, []reply{rejected}, []string{"500 Application error", "unsupported output"}},
		{"raw speaker", "external_speaker", []string{"external_speaker"}, []reply{rejected}, []string{"500 Application error"}},
		{"line out", "LineOut", []string{"lineout"}, []reply{ok}, nil},
		{"line out rejected", "lineout", []string{"lineout"}, []reply{rejected}, []string{"500 Application error", "unsupported output"}},
		{"Bluetooth", "bt", []string{"bt_soundbar"}, []reply{rejected}, []string{"500 Application error"}},
		{"raw optical", "external_optical", []string{"external_optical"}, []reply{rejected}, []string{"500 Application error"}},
		{"raw soundbar", "soundbar", []string{"soundbar"}, []reply{ok}, nil},
		{"custom", "Custom_Output", []string{"Custom_Output"}, []reply{ok}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			got, err := setSoundOutput(func(uri string, payload any) (*SSAPResponse, error) {
				if calls >= len(tt.outputs) {
					t.Fatalf("unexpected request: %s %v", uri, payload)
				}
				want := map[string]string{"output": tt.outputs[calls]}
				if uri != "ssap://com.webos.service.apiadapter/audio/changeSoundOutput" || !reflect.DeepEqual(payload, want) {
					t.Fatalf("request %d: got %s %v, want changeSoundOutput %v", calls, uri, payload, want)
				}
				r := tt.replies[calls]
				calls++
				return r.resp, r.err
			}, tt.input)
			if calls != len(tt.outputs) {
				t.Fatalf("got %d requests, want %d", calls, len(tt.outputs))
			}
			if tt.wantErrors == nil {
				if err != nil || got != tt.outputs[calls-1] {
					t.Fatalf("got output %q, error %v, want %q", got, err, tt.outputs[calls-1])
				}
				return
			}
			for _, msg := range tt.wantErrors {
				if err == nil || !strings.Contains(err.Error(), msg) {
					t.Errorf("error %v should contain %q", err, msg)
				}
			}
			if cause := tt.replies[calls-1].err; cause != nil && !errors.Is(err, cause) {
				t.Errorf("error %v lost cause %v", err, cause)
			}
		})
	}
}
