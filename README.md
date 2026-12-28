# bemfa

用小爱同学控制电脑。只需在巴法云创建一个虚拟灯泡，`bemfa` 就能根据灯泡亮度执行网络唤醒、关机或重启。

## 示例：对小爱说「打开电脑」

1. 在巴法云创建灯泡主题 `ASSESTANT002`，将**昵称**设为「助手」。
2. 按照[巴法云接入米家指南](https://cloud.bemfa.com/docs/src/speaker_mi.html)绑定账号，确认米家中能看到名为「助手」的灯泡。
3. 在小爱同学中新增自定义指令，将触发语设为「打开电脑」，执行指令填写「**把助手的亮度调到百分之一**」，开启**静默执行**并保存。
4. 按下文完成配置并运行 `bemfa watch`，然后说「小爱同学，打开电脑」。检查日志中是否收到主题 `ASSESTANT002` 的 `on#1` 消息。此时只记录消息，不会唤醒电脑。

**小爱自定义指令只能用中文。** 执行指令里用昵称「助手」和「百分之一」，不要填 `ASSESTANT002` 或 `1%`。配置文件中则填写 `"device": "ASSESTANT"`，程序会为 `LIGHT` 设备自动追加 `002`。

| 触发语示例 | 小爱执行指令 | 预期消息 | 示例配置中的动作 |
| --- | --- | --- | --- |
| 打开电脑 | 把助手的亮度调到百分之一 | `on#1` | 通过局域网唤醒目标电脑 |
| 关闭电脑 | 把助手的亮度调到百分之二 | `on#2` | 立即关闭本机 Windows |
| 重启电脑 | 把助手的亮度调到百分之三 | `on#3` | 立即重启本机 Windows |
| 延时开机 | 把助手的亮度调到百分之四 | `on#4` | 等待 10 秒后唤醒目标电脑 |

> **注意**：在米家手动调节亮度也会触发规则。测试前请停止所有正在执行规则的实例，避免意外关机或重启。

## 配置与运行

1. 将 [config.example.json](config.example.json) 复制为 `config.json`。把两处 `WOL` 的 `mac` 改为目标电脑的网卡地址，并按下方部署说明保留本机需要的规则。
2. 设置环境变量 `BEMFA_TOKEN`，或将巴法云私钥填入 `mqtt.token`。环境变量优先。
3. 运行 `bemfa watch` 查看消息，再运行 `bemfa dry-run` 预览匹配的动作。每次切换模式前按 `Ctrl+C` 退出。
4. 确认无误后运行 `bemfa` 或 `bemfa subscribe` 执行规则。如需取消订阅，运行 `bemfa unsubscribe`。

用 `-c` 或 `--config` 指定配置文件，参数可放在模式前后。程序优先使用命令行指定的路径，其次读取 `BEMFA_CONFIG`，默认使用当前工作目录下的 `config.json`。

```sh
bemfa watch --config config.json
bemfa dry-run --config custom.json
```

所有模式都会在连接前使用内嵌的 [JSON Schema](https://raw.githubusercontent.com/yvvw/bemfa/main/config.schema.json) 校验配置。校验失败时程序会报错退出。修改配置后请重启程序。

## 部署

要在电脑关机后唤醒它，可在同一局域网内分两台设备运行 `bemfa`：

- **常开设备**保留亮度 1 和 4 的规则，负责发送网络唤醒包。Linux 不支持 Windows 电源操作，需删除相应规则。
- **目标 Windows 电脑**保留亮度 2 和 3 的规则，负责本机关机和重启。

两台设备共用同一巴法云私钥时，请确认两个客户端都能保持在线并收到消息。

## 规则与连接

- 同一设备的每条规则必须使用不同的亮度值，范围为 1 到 100 的整数。支持带 RGB 或色温字段的[灯泡消息](https://cloud.bemfa.com/docs/src/device-messages/light.html)。只有 `watch` 模式会显示保留消息。
- 动作按顺序执行，任一动作失败后停止。可在动作之间插入 `{"type":"DELAY","duration":"10s"}` 等待 10 秒。
- 动作超时 `timeout` 默认为 `10s`，规则冷却时间 `cooldown` 默认为 `5s`。Windows 关机和重启共用 30 秒冷却时间。
- MQTT 默认连接 `ssl://bemfa.com:9503`，连接超时 `connect_timeout` 和操作超时 `op_timeout` 均默认为 `5s`。使用明文 TCP 时需将 `allow_plaintext` 设为 `true`。

## 开发

使用 Go 1.27，运行 `go vet ./...` 和 `go test ./...`。Linux CI 还会运行 `go test -race ./...`。
