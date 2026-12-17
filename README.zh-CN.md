# MQScope

[English](README.md) · [持续集成](https://github.com/hantiany/mqscope/actions/workflows/ci.yml) · [Apache-2.0](LICENSE)

MQScope 是一款面向 RocketMQ 5.x 的桌面消息查看器。你可以观察实时消息，按 Key 关联不同主题中的事件，并对照消息 ID、Tag 和投递次数查看 JSON。启动时自动进入离线演示，连接信息由你填写。

![通过订单、支付、通知三个模拟主题查看消息](docs/preview.png)

## 选择接入方式

| 模式 | 可以查看 | 对消息服务的影响 |
| --- | --- | --- |
| 演示 | 本机生成的订单、支付和通知 | 无需联网 |
| 只读 | 主题路由、受权限限制的队列末位点及其变化 | 只查元数据，不加入消费组 |
| Go 旁路 | 本机 Go 服务主动转发的消息副本 | 原服务继续控制消费、重试和 ACK |
| 消费 | 一到八个主题的实时消息正文 | 使用独立消费组接收并确认消息 |

**只有业务消费组时，建议先选只读。** 如果要看正文，可以给本机服务接入 [Go 旁路](sdk/mqtap/README.md)，或者申请单独的查看器消费组。复用业务组可能会分走应用原本应收到的消息。

## 在 Mac 上运行

安装 Xcode 命令行工具、Go 1.26 或更高版本、Node.js 22.16 或更高版本和 npm。项目使用 Wails v2、Vue 3 和 TypeScript，无需单独安装 Wails CLI。

```sh
git clone https://github.com/hantiany/mqscope.git
cd mqscope
make test package-mac
open dist/MQScope.app
```

构建脚本会生成适配本机架构的应用和 ZIP 压缩包。应用采用本地临时签名，尚未经过 Apple 公证。Ubuntu 24.04 可安装 `pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` 后执行 `make test build`，再运行 `./dist/MQScope`。开发前端时可以执行 `cd frontend && npm ci && npm run dev`，浏览器支持离线演示。

## 用本机样例试一次

1. 打开「连接 → Go 旁路 → 启动监听」，复制界面显示的套接字路径。
2. 在仓库根目录，用同一系统用户运行下面的命令。把示例路径替换为刚才复制的路径。
3. 点选一条消息，再点击右侧 Key，就能看到同一订单在不同主题中的记录。在终端按 Ctrl+C 结束样例。

```sh
MQSCOPE_TAP='/path/from/the/viewer' go run ./examples/tap
```

[Go 旁路 SDK](sdk/mqtap) 使用 macOS 或 Linux 本机 Unix 套接字。预览可能被截断或丢弃。请在调用 `mqtap.Observe` 前完成字段筛选和脱敏。

## 连接 RocketMQ

- **只读观察**　选择「连接 → 只读」，填写单个 5.x gRPC Proxy 接入点，格式为 `host:port`。使用当前网络可达的地址和对应凭据。阿里云预设会从实例域名第一段推断命名空间，并去除末尾的 `-vpc` 路由后缀，请核对推断结果。公网访问请使用 [RocketMQ 5.x 实例用户名和密码](https://help.aliyun.com/zh/apsaramq-for-rocketmq/faq-about-features)。仅当 VPC 已启用免密身份识别时，才可同时留空。如需自定义，选择「自建」手工填写。
- **查看位点**　填写已知的主题名。只读模式约每 15 秒采样一次。若服务端不支持 `QueryOffset` 或当前权限受限，可能只能查看路由。缺失或无法比较的值显示为横线。队列末位点变化不能用于判断消费积压。
- **独立消费**　先创建并授权专用消费组，例如 `MQSCOPE_lab`。程序要求组名以 `MQSCOPE_` 开头，实际独占情况仍需自行核实。每个主题可填一个精确匹配的 Tag，留空表示全部。确认后，消息进入内存队列便会触发 ACK。暂停显示期间仍会消费，点击「停止」才会断开。
- **连接配置**　使用凭据时必须开启 TLS，证书需受操作系统信任。主动保存连接后，本机会记录名称、接入点、命名空间、主题、组、标签及连接选项。用户名和密码不会写入连接配置。

首版面向 RocketMQ 5.x 的 v2 gRPC 协议，协议测试使用模拟代理。不同云厂商的接口和权限可能有差异，建议先在隔离的测试主题与独立组验证。当前版本暂不支持历史消息查询、发送消息或资源管理。

## 查看消息

图表统计当前缓存中符合筛选条件的最近 60 秒记录。窗口最多保留 500 条记录，正文达到容量限制时会提前淘汰旧记录。点击消息可以固定详情，点击「跟随最新」可恢复跟踪。搜索覆盖主题、Tag、ID、Key 和正文。格式化 JSON 会保留大整数原文，超长预览会显示截断提示。

暂停显示会保留当前快照，后台继续接收。停止连接后仍可查看现有记录。点击清空按钮或切换会话可清除列表。应用没有持久化消息历史。

## 参与项目

[贡献指南](CONTRIBUTING.md) · [安全问题报告](SECURITY.md) · [更新日志](CHANGELOG.md) · [Apache License 2.0](LICENSE) · [第三方许可](THIRD_PARTY_NOTICES.txt)

MQScope 是独立社区项目，与 Apache 软件基金会和云服务商无隶属关系。
