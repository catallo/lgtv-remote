package main

import (
	"encoding/json"
	"fmt"
)

func setScreen(exchange func(string, any) (*SSAPResponse, error), on bool) error {
	method, want := "turnOffScreen", "Screen Off"
	if on {
		method, want = "turnOnScreen", "Active"
	}
	resp, err := exchange("ssap://com.webos.service.tvpower/power/"+method, nil)
	if err != nil {
		return err
	}
	// Retry only when the TV explicitly says the modern method is unavailable.
	legacy := resp.Type == "error" && resp.Error == "404 no such service or method"
	if legacy {
		resp, err = exchange("ssap://com.webos.service.tv.power/"+method, map[string]string{"standbyMode": "active"})
		if err != nil {
			return err
		}
	}

	var result struct {
		ReturnValue *bool
		ErrorCode   string
	}
	decodeErr := json.Unmarshal(resp.Payload, &result)
	if resp.Type == "response" && resp.Error == "" && decodeErr == nil && result.ErrorCode == "" && result.ReturnValue != nil && *result.ReturnValue {
		return nil
	}
	failure := fmt.Errorf("TV screen command failed (%s): %s %s", resp.Type, resp.Error, resp.Payload)
	// Only the reported webOS 3.5 error can be overridden by a fresh state check.
	if !legacy || resp.Type != "error" || resp.Error != "500 Application error" ||
		decodeErr != nil || result.ReturnValue == nil || *result.ReturnValue ||
		result.ErrorCode != "POWER_ERROR_0005" {
		return failure
	}
	status, err := exchange("ssap://com.webos.service.tvpower/power/getPowerState", nil)
	if err != nil {
		return fmt.Errorf("%w (checking screen state: %w)", failure, err)
	}
	var power struct {
		ReturnValue bool
		State       string
		Processing  string
		ErrorCode   string
	}
	if status.Type != "response" || status.Error != "" || json.Unmarshal(status.Payload, &power) != nil ||
		!power.ReturnValue || power.ErrorCode != "" || power.Processing != "" || power.State != want {
		return fmt.Errorf("%w (could not confirm %q: %s %s)", failure, want, status.Error, status.Payload)
	}
	return nil
}
