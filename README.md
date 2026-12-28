# bemfa

Control a PC through a Bemfa MQTT light. Set `device` to `PC` and `type` to `LIGHT` for topic `PC002`.

| Brightness | Message | Action |
| --- | --- | --- |
| 1% | `on#1` | Wake the target PC over LAN |
| 2% | `on#2` | Shut down the local Windows PC |
| 3% | `on#3` | Restart the local Windows PC |
| 4% | `on#4` | Wait 10 seconds, then wake the target PC over LAN |

**Manual brightness changes can shut down or restart the PC immediately.** Stop live instances before testing.

## Setup

1. Copy [config.example.json](config.example.json) to `config.json`. Replace the sample MAC address.
2. Set `BEMFA_TOKEN` or enter `mqtt.token`. The environment variable takes precedence.
3. Run `bemfa watch` to inspect messages, then `bemfa dry-run` to preview actions. Stop each mode with Ctrl+C.
4. Run `bemfa` to execute rules. Use `bemfa unsubscribe` to remove subscriptions.

Use `-c` or `--config` before or after the mode. The flag overrides `BEMFA_CONFIG`. By default, Bemfa reads `config.json` from the working directory.

```sh
bemfa -c custom.json watch
bemfa dry-run --config custom.json
```

All modes validate the configuration against the embedded [JSON Schema](https://raw.githubusercontent.com/yvvw/bemfa/main/config.schema.json) before connecting. Restart after edits.

## Deployment

For a two-host setup, keep rules 1 and 4 on an always-on LAN host and rules 2 and 3 on the Windows PC. Linux rejects Windows actions. Verify that both clients stay connected with the same Bemfa key.

## Rules

- Assign each device a unique integer brightness per rule (1 to 100). Optional RGB and color temperature fields are accepted. Retained messages appear only in `watch`.
- Actions run in order and stop on failure. Insert `{"type":"DELAY","duration":"10s"}` between actions to wait.
- Action `timeout` defaults to `10s`. Rule `cooldown` defaults to `5s`. Windows power actions share a 30-second cooldown.
- MQTT defaults to `ssl://bemfa.com:9503`. Both `connect_timeout` and `op_timeout` default to `5s`. Plain TCP requires `allow_plaintext` set to `true`.

## Development

Use Go 1.27. Run `go vet ./...` and `go test ./...`. Linux CI also runs `go test -race ./...`.

[Voice control](https://cloud.bemfa.com/docs/src/speaker_mi.html) | [Light messages](https://cloud.bemfa.com/docs/src/device-messages/light.html)
