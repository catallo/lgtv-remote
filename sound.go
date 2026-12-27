package main

import (
	"fmt"
	"strings"
)

func setSoundOutput(exchange func(string, any) (*SSAPResponse, error), name string) (string, error) {
	change := func(target string) (applicationError bool, err error) {
		resp, err := exchange("ssap://com.webos.service.apiadapter/audio/changeSoundOutput", map[string]string{"output": target})
		if err != nil {
			return false, err
		}
		if resp.Type != "error" {
			return false, nil
		}
		detail := resp.Error
		if len(resp.Payload) > 0 {
			detail += " " + string(resp.Payload)
		}
		return resp.Error == "500 Application error", fmt.Errorf("TV error: %s", detail)
	}

	target := resolveSoundAlias(name)
	applicationError, err := change(target)
	if err == nil {
		return target, nil
	}
	if !applicationError {
		return "", err
	}

	// Match the original alias so explicit TV identifiers stay literal.
	var fallback string
	switch strings.ToLower(name) {
	case "arc", "hdmi_arc", "earc":
		fallback = "external_speaker"
	case "optical":
		fallback = "soundbar"
	default:
		return "", err
	}
	if _, fallbackErr := change(fallback); fallbackErr != nil {
		return "", fmt.Errorf("%s: %w; %s: %w", target, err, fallback, fallbackErr)
	}
	return fallback, nil
}
