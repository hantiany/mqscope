# MQScope

[简体中文](README.zh-CN.md) · [![CI](https://github.com/hantiany/mqscope/actions/workflows/ci.yml/badge.svg)](https://github.com/hantiany/mqscope/actions/workflows/ci.yml) · [Apache-2.0](LICENSE)

MQScope is a desktop inspector for RocketMQ 5.x. Follow live events, find the messages that share an order key, and inspect JSON side by side with delivery metadata. The app starts with a simulated stream and makes no broker connection until you choose one.

![MQScope displaying a payment and the order events that preceded it](docs/preview.png)

## Pick a mode

| Mode | What appears in the viewer | Effect on the broker |
| --- | --- | --- |
| **Demo** | Orders, payments and notifications generated locally | None |
| **Watch** | Topic routes, queue end offsets and changes when permitted | Metadata queries only. No consumer group |
| **Go tap** | Copies of events a local Go service chooses to share | The service retains control of delivery and ACKs |
| **Consumer** | Live messages from one to eight topics | Receives and acknowledges messages in a dedicated group |

**Have only your application's consumer group?** Use Watch for metadata. To inspect bodies, instrument a local service with [Go tap](sdk/mqtap/README.md) or provision a separate consumer group. Reusing a business group can divert deliveries from its other consumers.

## Run on macOS

Install Xcode Command Line Tools, Go 1.26 or newer and Node.js 22.16 or newer with npm. The build uses Wails v2, Vue 3 and TypeScript. The Wails CLI is optional.

```sh
git clone https://github.com/hantiany/mqscope.git
cd mqscope
make test package-mac
open dist/MQScope.app
```

The build produces an ad hoc signed app and a ZIP for the host architecture. These builds are not Apple-notarized. On Ubuntu 24.04 install `pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` and run `make test build`, then `./dist/MQScope`. For frontend development run `cd frontend && npm ci && npm run dev`. The browser preview supports Demo.

## Try a message in one minute

1. Select **Connect → Go tap → Start listener**. Copy the socket path.
2. From the repository root, replace the path below and run the example as the same local user.
3. Select a message, then click its **Key** to find related events. Press Ctrl+C in the terminal to end the example.

```sh
MQSCOPE_TAP='/path/from/the/viewer' go run ./examples/tap
```

The optional [Go package](sdk/mqtap) uses a local Unix socket on macOS and Linux. It sends bounded previews on a best-effort basis. Redact sensitive fields in your application before calling `mqtap.Observe`.

## Connect to a proxy

- Open **Connect → Watch** and enter one RocketMQ 5.x **gRPC proxy** endpoint as `host:port`. Use the endpoint and credentials authorized for your network. Supply the namespace if required. The Alibaba Cloud preset infers it from the first DNS label and removes a trailing `-vpc` routing suffix. Check the inferred value. For public access, enter the [RocketMQ 5.x instance username and password](https://help.aliyun.com/zh/apsaramq-for-rocketmq/faq-about-features). Leave both blank only if VPC identity authentication is enabled. For a different namespace, use the manual configuration.
- Add the topic names you already know. Watch collects samples about 15 seconds apart. Proxies that deny `QueryOffset` can still return routes. Missing or incomparable values appear as a dash. End offset changes do not measure consumer lag.
- For **Consumer**, create and authorize a separate group such as `MQSCOPE_lab`. The `MQSCOPE_` prefix is mandatory and cannot prove the group is unused. Enter one exact tag per topic or leave it blank for all tags. After confirmation, MQScope acknowledges messages as they enter its in-memory queue, even if the display is paused. Use **Stop** to disconnect.
- Use TLS with a system-trusted certificate for all authenticated connections. Explicitly saved profiles store names, endpoints, namespaces, topics, groups, tags and connection options locally. They exclude usernames and passwords.

The initial version targets the v2 gRPC protocol. Compatibility tests use a simulated proxy. Validate provider-specific behavior with a disposable topic and dedicated group before relying on it. Historical broker queries, publishing and resource administration are outside this release.

## Reading the stream

The chart counts matching **buffered** events over the last 60 seconds. The window keeps at most 500 rows and evicts older previews when it reaches its text budget. Clicking a row pins its details while it remains in the list. Use **Follow latest** to resume tracking. Search covers topic, tag, ID, key, and body. JSON formatting preserves large integer tokens. The viewer marks truncated previews.

**Pause view** freezes a snapshot while ingestion continues. **Stop** keeps the current rows for inspection. Use the trash button to clear the display, or start another session. The app does not maintain a message archive.

## Project

- [Contributing and testing](CONTRIBUTING.md) · [Security reports](SECURITY.md) · [Release notes](CHANGELOG.md)
- [Apache License 2.0](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.txt)

MQScope is an independent community project. It is unaffiliated with the Apache Software Foundation and cloud providers.
