# bemfa

用小爱同学控制电脑。只需在巴法云创建一幅虚拟窗帘，`bemfa` 就能根据窗帘开合百分比执行网络唤醒、关机或重启。

## 示例：对小爱说「打开电脑」

1. 在巴法云创建窗帘主题 `ASSESTANT009`，将**昵称**设为「助手」。
2. 按照[巴法云接入米家指南](https://cloud.bemfa.com/docs/src/speaker_mi.html)绑定账号，确认米家中能看到名为「助手」的窗帘。
3. 在小爱同学中新增自定义指令，将触发语设为「打开电脑」，执行指令填写「**把助手打开到百分之一**」，开启**静默执行**并保存。
4. 按下文完成配置并运行 `bemfa --watch`，然后说「小爱同学，打开电脑」。检查日志中是否收到主题 `ASSESTANT009` 的 `on#1` 消息。此时只记录消息，不会唤醒电脑。

**小爱自定义指令只能用中文。** 执行指令里用昵称「助手」和「百分之一」，不要填 `ASSESTANT009` 或 `1%`。配置文件中则填写 `"device": "ASSESTANT"`，程序会为 `CURTAIN` 设备自动追加 `009`。

程序只匹配配置中的 `on#百分比`（1 到 100）。示例忽略 `on`、`off`、`pause` 和 `on#100`。

> **注意**：在米家手动调节开合百分比也会触发规则。测试前请停止所有正在执行规则的实例，避免意外关机或重启。

## 配置与运行

1. 设置环境变量 `BEMFA_TOKEN`，或将巴法云私钥填入 `mqtt.token`。
2. 运行 `bemfa --watch` 查看消息，再运行 `bemfa --dry-run` 预览匹配的动作。
3. 确认无误后运行 `bemfa`，默认订阅主题并执行规则。按 `Ctrl+C` 退出。

```sh
bemfa --watch --config config.json
bemfa --dry-run --config custom.json
```

## 支持的动作

| 动作 | 说明 |
| --- | --- |
| `WOL` | 向指定 MAC 地址发送网络唤醒包，唤醒局域网内的目标电脑。 |
| `WINDOWS_SHUTDOWN` | 立即关闭运行 `bemfa` 的 Windows 电脑。 |
| `WINDOWS_REBOOT` | 立即重启运行 `bemfa` 的 Windows 电脑。 |
| `DELAY` | 等待 `duration` 指定的时长后，再执行下一个动作。 |
