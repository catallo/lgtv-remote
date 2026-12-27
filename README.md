# lgtv-remote

A simple CLI to control LG webOS TVs. Written in Go, single binary, no dependencies. Use it in your scripts, cron jobs, or hand it to your AI agent.

Works with LG webOS TVs from 2016 onwards (webOS 3.0+).

### Pre-built binaries

Pre-built binaries are available for the following platforms:

**Linux:** amd64, arm64, arm, 386, mips, mips64, mipsle, mips64le, ppc64, ppc64le, riscv64, s390x, loong64

**macOS:** amd64 (Intel), arm64 (Apple Silicon)

**Windows:** amd64, arm64, 386

**FreeBSD:** amd64, arm64, arm, 386

**OpenBSD:** amd64, arm64, arm, 386, ppc64, riscv64

**NetBSD:** amd64, arm64, arm, 386

Download from the [Releases](https://github.com/catallo/lgtv-remote/releases) page.

### Automated builds and releases

[GitHub Actions](https://github.com/catallo/lgtv-remote/actions/workflows/build.yml)
runs `go test -race` and `go vet`, then cross-compiles all 32 platform/architecture
combinations listed above with the current stable Go toolchain and CGO disabled.
It runs on pushes and pull requests to `master`, on version tags matching `v*`,
and manually through the Actions page.

Each successful run provides a `lgtv-remote-binaries` artifact containing the
binaries and a `SHA256SUMS` file. Actions artifacts expire after seven days and
require a GitHub login to download. ZIP downloads do not preserve executable
permissions; run `chmod +x lgtv-remote-<os>-<arch>` on Unix after extracting.
Cross-compilation does not imply runtime testing on every target platform.

Pushing a **new** version tag (for example, `v0.2.0`) publishes the same tested
binaries and checksums as permanent Release assets, with GitHub-generated release
notes. Existing releases are not overwritten. Ordinary branch builds and manual
runs do not publish releases. No personal access token or other repository secret
is needed; only the release job receives write access to repository contents.

To verify a downloaded binary, download `SHA256SUMS` from the same release and run:

```sh
# Example for Linux amd64; check only the binary you downloaded.
grep '  lgtv-remote-linux-amd64$' SHA256SUMS | sha256sum --check -
```

Build output stays in the ignored `dist/` directory and is never committed to Git.
Older releases, including `v0.1.0`, predate this automation.

## Install

Download the binary for your platform from [Releases](https://github.com/catallo/lgtv-remote/releases) and put it in your PATH:

```
# Example for Linux amd64
curl -L https://github.com/catallo/lgtv-remote/releases/latest/download/lgtv-remote-linux-amd64 -o lgtv-remote
chmod +x lgtv-remote
sudo mv lgtv-remote /usr/local/bin/
```

Or build from source:

```
go install github.com/catallo/lgtv-remote@latest
```

## Setup

```
lgtv-remote setup
```

This will:
1. Scan your network for LG TVs (SSDP)
2. Pair with your TV (accept the prompt on screen)
3. Save config to `~/.config/lgtv-remote/`

## Usage

```
  setup                         Interactive first-run setup wizard
  discover                      Discover LG TVs on the network (SSDP)
  on                            Wake-on-LAN (turn on)
  off                           Turn off
  volume                        Get current volume
  volume <0-100>                Set volume
  volume up|down                Volume up/down
  mute                          Toggle mute
  mute on|off                   Mute/unmute
  app                           Show current app
  apps                          List all installed apps
  launch <app-id>               Launch app by ID
  input                         Show current input
  inputs                        List all inputs
  input <HDMI_1|HDMI_2|...>     Switch input
  channel                       Current channel
  channels                      List channels
  channel <number>              Switch to channel
  toast <message>               Show toast notification
  play                          Media play
  pause                         Media pause
  stop                          Media stop
  rewind                        Media rewind
  ff                            Media fast forward
  info                          System info
  screen-off                    Turn screen off (audio stays)
  screen-on                     Turn screen on
  text <text>                   Insert text (for search fields)
  sound                         Get current sound output
  sound <output>                Set sound output (tv/headphone/arc/bt/optical/lineout)
  root-status                   Check root, SSH and Homebrew root service
  bt-devices                    List paired Bluetooth devices (rooted TV)
  bt-connect <name|address>     Connect Bluetooth audio device and switch output
  bt-disconnect <name|address>  Disconnect Bluetooth audio device
  btn [button...]               Send button press (UP/DOWN/LEFT/RIGHT/ENTER/HOME/BACK...)
  click                         Click at current pointer position
  move <dx> <dy>                Move pointer (relative)
  scroll <dx> <dy>              Scroll

Flags:
  -i, --ip <addr>               TV IP address
  --key-file <path>             Client key file
  -j, --json                    JSON output
  -h, --help                    Show this help
```

Configuration:
  Config file: ~/.config/lgtv-remote/config.json
  Client key:  ~/.config/lgtv-remote/client_key.txt
  Env vars:    LGTV_IP, LGTV_MAC

  Priority: CLI flags > config file > environment variables
  Run `lgtv setup` for interactive first-run configuration.

Override with flags (`-i`, `--key-file`) or env vars (`LGTV_IP`, `LGTV_MAC`).

### Power and screen control

`on` sends the magic packet from the local IPv4 address with the most specific
subnet matching the TV IP, using that subnet's broadcast address on UDP port 9.
Without a matching broadcast interface or a valid TV IPv4 address, it falls back
to `255.255.255.255`. A successful send does not confirm that the TV woke up.

`screen-on` and `screen-off` first call `turnOnScreen` or `turnOffScreen` on
`ssap://com.webos.service.tvpower/power/` without a payload (newer webOS).
Only `404 no such service or method` triggers one retry on the legacy
`ssap://com.webos.service.tv.power/` service with `{"standbyMode":"active"}`.

Only for the legacy webOS 3.5 `500 Application error` with `POWER_ERROR_0005` and
`returnValue: false`, the CLI checks `getPowerState` once. It accepts only a
successful, settled `Active` (on) or `Screen Off` (off) response matching the
command. Availability, timing and the meaning of `Active` for the display
remain unverified on firmware 06.10.60. If confirmation fails, the CLI
reports the original error even if the display switched.

### Sound output

- `lgtv-remote sound arc` tries `external_arc` first, then `external_speaker` if needed.
  The aliases `hdmi_arc` and `earc` behave the same way.
- `lgtv-remote sound optical` tries `external_optical` first, then `soundbar` if needed.
- `lgtv-remote sound lineout` selects Line Out using `lineout`.

ARC and optical retry once only when the TV returns the exact error
`500 Application error`. Pairing failures, transport failures and other TV
errors never trigger a retry. The CLI prints the identifier that succeeded
or reports both failures. Explicit identifiers such as `external_arc`,
`external_speaker`, `external_optical` and `soundbar` always send one request.

#### Reported compatibility

Thanks to the user who reported these results in
[issue #4](https://github.com/catallo/lgtv-remote/issues/4) for model
`HE_DTV_W17H_AFADABAA` running webOS 3.5, firmware `06.10.60`.
Our automated tests simulate TV responses. We have not independently
verified these results on that hardware.

| Output | CLI command | Reported working identifier |
| --- | --- | --- |
| TV | `sound tv` | `tv_speaker` |
| HDMI ARC | `sound arc` | `external_speaker` |
| Optical | `sound optical` | `soundbar` |
| Bluetooth | `sound bt` | `bt_soundbar` |
| Line Out | `sound lineout` | `lineout` |
| Headphones | `sound headphone` | `headphone` |

The user observed the volume scenario `mastervolume_lineout` for Line Out.
Use `lineout` as the output identifier.

### Rooted-TV Bluetooth control

Use `lgtv-remote root-status` to verify Homebrew Channel, SSH authentication,
uid 0, the Homebrew root service and Bluetooth-control readiness.

Direct Bluetooth device selection requires Homebrew Channel root SSH access with
public-key authentication. Configure the private key and friendly aliases in
`config.json`:

```json
{
  "root_ssh_key": "/path/to/private/key",
  "bluetooth_aliases": {
    "airpods": "aa:bb:cc:dd:ee:ff",
    "bose": "11:22:33:44:55:66"
  }
}
```

Keep Telnet disabled. Bluetooth addresses are validated before commands are sent.
The TV SSH host key must already be present in the executing user's `known_hosts`;
the tool deliberately refuses unknown or changed host keys. `bt-connect` uses the
retail-TV `btaudiosrc` service and requests both connection and audio routing, but
the final result remains device- and firmware-dependent.

## JSON output

Use `-j` for machine-readable output.

## Compatibility

Tested with webOS 6.0 (2021). Should work with any LG webOS TV from 2016+ (webOS 3.0 and newer). Older models (2014-2015, webOS 1-2) used a different connection method and are not supported.

## License

MIT
