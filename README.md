# bemfa

通过一个巴法云 MQTT 字符串灯泡控制 PC。米家中把三句小爱自定义指令分别绑定到同一盏灯的亮度。设备名填 `PC`，`LIGHT` 自动追加 `002`，三条规则只订阅一次 `PC002`。

| 小爱口令 | 米家执行动作 | 下行消息示例 | 本地动作 |
| --- | --- | --- | --- |
| PC 开机 | PC 亮度设为 1% | `on#1` | `WOL` 向目标网卡发送唤醒包 |
| PC 关机 | PC 亮度设为 2% | `on#2` | `WINDOWS_SHUTDOWN` 立即关闭本机 |
| PC 重启 | PC 亮度设为 3% | `on#3` | `WINDOWS_REBOOT` 立即重启本机 |

**手动调光、场景和语音产生相同消息时，程序无法区分来源。** 不要把虚拟灯加入日常照明场景。调试前先停止所有正式运行的实例，避免测试时关机或重启。冷却只防重复，首次匹配立即执行。

## 首次运行

在 PowerShell 7 中复制完整示例，填写目标网卡的真实 MAC。示例中的 `02:00:00:00:00:01` 仅作占位。若使用源码，可将 `./bemfa.exe` 换为 `go run .`。

```powershell
Copy-Item config.example.json config.json
notepad config.json
$env:BEMFA_TOKEN = Read-Host '巴法云私钥' -MaskInput
./bemfa.exe watch
```

依次触发三个口令，核对主题、消息和重复调光是否下发。按 Ctrl+C 退出，再用 `./bemfa.exe dry-run` 核对动作映射。确认无误后退出模拟，运行 `./bemfa.exe`。

| 模式 | 行为 |
| --- | --- |
| `watch` | 显示主题、原始消息和保留标记，不执行动作 |
| `dry-run` | 显示每次匹配的动作顺序，跳过实际执行、等待和冷却 |
| 无参数或 `subscribe` | 持续订阅并执行规则 |
| `unsubscribe` | 取消订阅后退出，默认使用规则生成的所有主题。可设置 `"unsubscribe":{"topics":["PC002"],"times":1}` |

所有模式在连接前自动校验，配置错误会报错退出。默认读取工作目录的 `config.json`，可用 `BEMFA_CONFIG` 指定路径。运行时使用内嵌 [JSON Schema](bemfa.schema.json)，编辑器用 `$schema` 获得补全。旧配置不兼容，请从示例重新生成。修改配置后重启程序。

## 分机部署

关机后的 PC 无法自行发送唤醒包。推荐把 [Linux 唤醒端示例](config.linux.example.json) 放在同一局域网的常驻主机上，改名为 `config.json`，填写 PC 的 MAC 并启用目标机 WOL。Windows 端从[完整示例](config.example.json)中删除第 1 条规则，只保留 2、3。Linux 加载 Windows 动作会在启动时报错，包括调试模式。

客户端使用巴法云私钥作为 MQTT Client ID。尚未确认同一私钥能否在两台主机上稳定并发订阅。分机部署前用两端的 `watch` 检查能否同时持续接收、是否反复重连。若互相挤下线，需先解决接入端的多客户端限制。

## 匹配和执行

- 仅支持 `LIGHT`。`device` 区分大小写，不含类型后缀。`payload` 是 1 到 100 的整数，同一设备不可重复。接受 `on#1`、`on#1#16777215`、`on#1#16777215#3000` 等格式。可选 RGB 为 0 到 16777215，色温为 2000 到 9000 K。只有亮度参与匹配。忽略单独的 `on`、`off`、畸形消息及带保留标记的命令。
- `actions` 顺序执行，失败或超时即停止。同一规则执行中及结束后的 `cooldown` 内丢弃重复消息，默认 `5s`。不同规则可以并发。每条规则最多包含一个电源动作。整个进程的关机和重启互斥，成功后共享 30 秒冷却。
- `WOL` 使用 IPv4 广播 `255.255.255.255:9`，可用 `interface` 指定发送端网卡。WOL 和 Windows 操作的 `timeout` 默认 `10s`。`DELAY` 仅使用 `duration`，退出时取消等待。支持 `500ms`、`10s`、`1m30s` 等正时长。

例如间隔 10 秒发送两次唤醒包，可将第一条规则的 `actions` 替换为以下数组。

```json
[
  {"type":"WOL","mac":"02:00:00:00:00:01","timeout":"3s"},
  {"type":"DELAY","duration":"10s"},
  {"type":"WOL","mac":"02:00:00:00:00:01"}
]
```

## MQTT 和构建

默认 `mqtt.server` 为 `ssl://bemfa.com:9503`，校验证书且要求 TLS 1.2 以上。明文 `tcp://` 需显式启用 `mqtt.allow_plaintext`。`BEMFA_TOKEN` 优先于 `mqtt.token`。不要提交真实私钥。`mqtt.connect_timeout` 与 `mqtt.op_timeout` 默认均为 `5s`。订阅使用 QoS 0，失败主题从 1 秒开始指数退避，最长 60 秒，重连后恢复订阅。

参考[巴法云小爱接入](https://cloud.bemfa.com/docs/src/speaker_mi.html)和[灯泡消息格式](https://cloud.bemfa.com/docs/src/device-messages/light.html)。使用 Go 1.27 执行 `go vet ./...` 和 `go test ./...`，Linux CI 另执行 `go test -race ./...`。
