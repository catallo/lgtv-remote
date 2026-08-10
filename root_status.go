package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const rootStatusTimeout = 8 * time.Second

type rootStatus struct {
	Homebrew         bool   `json:"homebrew"`
	SSHReachable     bool   `json:"ssh_reachable"`
	SSHAuthenticated bool   `json:"ssh_authenticated"`
	Root             bool   `json:"root"`
	RootService      bool   `json:"root_service"`
	BluetoothControl bool   `json:"bluetooth_control"`
	Detail           string `json:"detail,omitempty"`
}

func checkRootStatus(ip string, cfg Config) rootStatus {
	status := rootStatus{}
	if net.ParseIP(ip) == nil {
		status.Detail = fmt.Sprintf("root status requires a literal TV IP address, got %q", ip)
		return status
	}

	connection, err := net.DialTimeout("tcp", net.JoinHostPort(ip, "22"), 3*time.Second)
	if err != nil {
		status.Detail = "root SSH is not reachable"
		return status
	}
	status.SSHReachable = true
	connection.Close()

	key, err := resolveRootSSHKey(cfg)
	if err != nil {
		status.Detail = err.Error()
		return status
	}

	uid, err := rootSSHUID(ip, key)
	if err != nil {
		status.Detail = err.Error()
		return status
	}
	status.SSHAuthenticated = true
	status.Root = uid == 0
	if !status.Root {
		status.Detail = fmt.Sprintf("SSH authenticated, but uid is %d instead of 0", uid)
		return status
	}

	raw, err := runRootLuna(ip, cfg, "luna://org.webosbrew.hbchannel.service/exec", map[string]string{"command": "id -u"})
	if err != nil {
		status.Detail = "root SSH works, but Homebrew root service is unavailable: " + err.Error()
		return status
	}
	serviceUID, err := parseRootServiceUID(raw)
	if err != nil {
		status.Detail = "Homebrew root service response is invalid: " + err.Error()
		return status
	}
	status.Homebrew = true
	status.RootService = serviceUID == 0
	status.BluetoothControl = status.Root && status.RootService
	if status.BluetoothControl {
		status.Detail = "rooted TV with authenticated SSH and working Homebrew root service"
	} else {
		status.Detail = fmt.Sprintf("Homebrew service runs as uid %d instead of 0", serviceUID)
	}
	return status
}

func rootSSHUID(ip, key string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rootStatusTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "ssh",
		"-tt",
		"-i", key,
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "ConnectTimeout=5",
		"root@"+ip,
		"id -u",
	)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return 0, fmt.Errorf("root SSH authentication timed out")
		}
		return 0, fmt.Errorf("root SSH authentication failed: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return parseUID(stdout.String())
}

func parseUID(output string) (int, error) {
	output = strings.ReplaceAll(output, "\r", "")
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		uid, err := strconv.Atoi(line)
		if err == nil {
			return uid, nil
		}
	}
	return 0, fmt.Errorf("SSH returned no numeric uid")
}

func parseRootServiceUID(raw json.RawMessage) (int, error) {
	var response struct {
		ReturnValue  bool   `json:"returnValue"`
		StdoutString string `json:"stdoutString"`
		StderrString string `json:"stderrString"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return 0, err
	}
	if !response.ReturnValue {
		return 0, fmt.Errorf("service returned failure: %s", strings.TrimSpace(response.StderrString))
	}
	return parseUID(response.StdoutString)
}

func printRootStatus(status rootStatus) {
	if jsonOutput {
		encoded, _ := json.MarshalIndent(status, "", "  ")
		fmt.Println(string(encoded))
		return
	}
	fmt.Printf("Homebrew Channel:     %v\n", status.Homebrew)
	fmt.Printf("SSH reachable:        %v\n", status.SSHReachable)
	fmt.Printf("SSH authenticated:    %v\n", status.SSHAuthenticated)
	fmt.Printf("Root uid=0:           %v\n", status.Root)
	fmt.Printf("Homebrew root service:%v\n", status.RootService)
	fmt.Printf("Bluetooth control:    %v\n", status.BluetoothControl)
	if status.Detail != "" {
		fmt.Printf("Status: %s\n", status.Detail)
	}
}
