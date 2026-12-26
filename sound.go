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
	// Some webOS 3.5 TVs call optical output "soundbar". Keep raw identifiers literal.
	if !applicationError || !strings.EqualFold(name, "optical") {
		return "", err
	}
	if _, fallbackErr := change("soundbar"); fallbackErr != nil {
		return "", fmt.Errorf("%s: %w; soundbar: %w", target, err, fallbackErr)
	}
	return "soundbar", nil
}
