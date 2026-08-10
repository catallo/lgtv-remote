package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	bluetoothCommandTimeout = 20 * time.Second
	bluetoothSettleTimeout  = 25 * time.Second
	bluetoothPollInterval   = 2 * time.Second
)

var bluetoothAddressPattern = regexp.MustCompile(`(?i)^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

type bluetoothDevice struct {
	Name              string   `json:"name"`
	Address           string   `json:"address"`
	Paired            bool     `json:"paired"`
	ConnectedProfiles []string `json:"connectedProfiles"`
	TypeOfDevice      string   `json:"typeOfDevice"`
}

type bluetoothDeviceList struct {
	ReturnValue bool              `json:"returnValue"`
	ErrorText   string            `json:"errorText,omitempty"`
	Devices     []bluetoothDevice `json:"devices"`
}

func listBluetoothDevices(ip string, cfg Config) ([]bluetoothDevice, error) {
	raw, err := runRootLuna(ip, cfg, "luna://com.webos.service.bluetooth2/device/getStatus", map[string]interface{}{})
	if err != nil {
		return nil, err
	}
	var response bluetoothDeviceList
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("decoding Bluetooth device list: %w", err)
	}
	if !response.ReturnValue {
		return nil, fmt.Errorf("Bluetooth device list failed: %s", response.ErrorText)
	}
	paired := make([]bluetoothDevice, 0, len(response.Devices))
	for _, device := range response.Devices {
		if device.Paired {
			paired = append(paired, device)
		}
	}
	return paired, nil
}

func connectBluetoothDevice(ip string, cfg Config, address string) (json.RawMessage, error) {
	if !bluetoothAddressPattern.MatchString(address) {
		return nil, fmt.Errorf("invalid Bluetooth address: %s", address)
	}
	address = strings.ToLower(address)
	devices, err := listBluetoothDevices(ip, cfg)
	if err != nil {
		return nil, fmt.Errorf("checking paired Bluetooth devices: %w", err)
	}
	paired := false
	for _, device := range devices {
		if strings.EqualFold(device.Address, address) {
			paired = true
			break
		}
	}
	if !paired {
		return nil, fmt.Errorf("Bluetooth device %s is not paired", address)
	}

	connectRaw, err := runRootLuna(ip, cfg, "luna://com.webos.service.btaudiosrc/connect", map[string]string{"address": address})
	if err != nil {
		return nil, err
	}
	if err := requireLunaSuccess(connectRaw, "Bluetooth connection"); err != nil {
		return nil, err
	}

	routeRaw, err := runRootLuna(ip, cfg, "luna://com.webos.service.apiadapter/audio/changeSoundOutput", map[string]string{"output": "bt_soundbar"})
	if err != nil {
		return nil, fmt.Errorf("Bluetooth connected but sound-output switch failed: %w", err)
	}
	if err := requireLunaSuccess(routeRaw, "Bluetooth sound-output switch"); err != nil {
		return nil, fmt.Errorf("Bluetooth connected but %w", err)
	}
	if err := waitForBluetoothProfile(ip, cfg, address, true); err != nil {
		return nil, err
	}
	return routeRaw, nil
}

func disconnectBluetoothDevice(ip string, cfg Config, address string) (json.RawMessage, error) {
	if !bluetoothAddressPattern.MatchString(address) {
		return nil, fmt.Errorf("invalid Bluetooth address: %s", address)
	}
	address = strings.ToLower(address)
	raw, err := runRootLuna(ip, cfg, "luna://com.webos.service.bluetooth2/a2dp/disconnect", map[string]string{"address": address})
	if err != nil {
		return nil, err
	}
	if err := requireLunaSuccess(raw, "Bluetooth disconnection"); err != nil {
		return nil, err
	}
	if err := waitForBluetoothProfile(ip, cfg, address, false); err != nil {
		return nil, err
	}
	return raw, nil
}

func waitForBluetoothProfile(ip string, cfg Config, address string, wantConnected bool) error {
	deadline := time.Now().Add(bluetoothSettleTimeout)
	for {
		devices, err := listBluetoothDevices(ip, cfg)
		if err == nil {
			for _, device := range devices {
				if strings.EqualFold(device.Address, address) {
					connected := len(device.ConnectedProfiles) > 0
					if connected == wantConnected {
						return nil
					}
					break
				}
			}
		}
		if time.Now().After(deadline) {
			state := "connect"
			if !wantConnected {
				state = "disconnect"
			}
			return fmt.Errorf("Bluetooth device %s did not %s within %s", address, state, bluetoothSettleTimeout)
		}
		time.Sleep(bluetoothPollInterval)
	}
}

func resolveBluetoothTarget(target string, cfg Config) (string, error) {
	target = strings.TrimSpace(target)
	if bluetoothAddressPattern.MatchString(target) {
		return strings.ToLower(target), nil
	}
	for name, address := range cfg.BluetoothAliases {
		if strings.EqualFold(strings.TrimSpace(name), target) {
			if !bluetoothAddressPattern.MatchString(address) {
				return "", fmt.Errorf("Bluetooth alias %q has invalid address", name)
			}
			return strings.ToLower(address), nil
		}
	}
	return "", fmt.Errorf("unknown Bluetooth device %q; use 'bt-devices' or configure bluetooth_aliases", target)
}

func printBluetoothDevices(devices []bluetoothDevice) {
	if jsonOutput {
		encoded, _ := json.MarshalIndent(map[string]interface{}{"devices": devices}, "", "  ")
		fmt.Println(string(encoded))
		return
	}
	for _, device := range devices {
		state := "disconnected"
		if len(device.ConnectedProfiles) > 0 {
			state = "connected: " + strings.Join(device.ConnectedProfiles, ",")
		}
		fmt.Printf("%-36s %-17s %s\n", device.Name, device.Address, state)
	}
}

func runRootLuna(ip string, cfg Config, uri string, payload interface{}) (json.RawMessage, error) {
	if net.ParseIP(ip) == nil {
		return nil, fmt.Errorf("root Bluetooth commands require a literal TV IP address, got %q", ip)
	}
	key, err := resolveRootSSHKey(cfg)
	if err != nil {
		return nil, err
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encoding Luna payload: %w", err)
	}
	remoteCommand := "luna-send -n 1 -f " + shellQuote(uri) + " " + shellQuote(string(payloadJSON))
	ctx, cancel := context.WithTimeout(context.Background(), bluetoothCommandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "ssh",
		"-tt",
		"-i", key,
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "ConnectTimeout=5",
		"root@"+ip,
		remoteCommand,
	)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("root Bluetooth command timed out")
		}
		return nil, fmt.Errorf("root Bluetooth command failed: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return extractJSONObject(stdout.Bytes())
}

func requireLunaSuccess(raw json.RawMessage, operation string) error {
	var response struct {
		ReturnValue bool   `json:"returnValue"`
		ErrorText   string `json:"errorText,omitempty"`
		ErrorCode   int    `json:"errorCode,omitempty"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return fmt.Errorf("decoding %s response: %w", operation, err)
	}
	if response.ReturnValue {
		return nil
	}
	if response.ErrorText != "" {
		return fmt.Errorf("%s failed (%d): %s", operation, response.ErrorCode, response.ErrorText)
	}
	return fmt.Errorf("%s failed", operation)
}

func resolveRootSSHKey(cfg Config) (string, error) {
	key := cfg.RootSSHKey
	if key == "" {
		key = os.Getenv("LGTV_ROOT_SSH_KEY")
	}
	if key == "" {
		return "", fmt.Errorf("root SSH key not configured; set root_ssh_key or LGTV_ROOT_SSH_KEY")
	}
	if strings.HasPrefix(key, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		key = filepath.Join(home, key[2:])
	}
	if _, err := os.Stat(key); err != nil {
		return "", fmt.Errorf("root SSH key %s: %w", key, err)
	}
	return key, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func extractJSONObject(output []byte) (json.RawMessage, error) {
	output = bytes.ReplaceAll(output, []byte("\r"), nil)
	start := bytes.IndexByte(output, '{')
	end := bytes.LastIndexByte(output, '}')
	if start < 0 || end < start {
		return nil, fmt.Errorf("Bluetooth command returned no JSON: %s", strings.TrimSpace(string(output)))
	}
	raw := bytes.TrimSpace(output[start : end+1])
	var check interface{}
	if err := json.Unmarshal(raw, &check); err != nil {
		return nil, fmt.Errorf("Bluetooth command returned invalid JSON: %w", err)
	}
	return json.RawMessage(raw), nil
}
