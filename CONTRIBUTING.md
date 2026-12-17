# Contributing to MQScope

For bugs, share the shortest reproduction you can make with Demo or synthetic messages. Follow [SECURITY.md](SECURITY.md) for suspected vulnerabilities.

## Run the checks

Use Go 1.26 or later, Node.js 22.16 or later, npm and Make. From the repository root, run the same checks as CI with `make test`. This installs frontend dependencies, tests and builds the UI, then runs the Go tests and `go vet`. Tests use local fixtures and an in-memory gRPC proxy. No RocketMQ account is required.

- For a desktop build, install the native Wails v2 dependencies for your platform and run `make test build`.
- For changes to sessions, the driver or Go tap, also run `go test -race ./...` on a platform with race detector support.
- To preview two synthetic messages on macOS or Linux, run `MQSCOPE_TAP= go run ./examples/tap`.

## Prepare a pull request

- Keep the change focused. Explain the user-visible effect and add a regression test for a bug fix.
- Format changed Go files with `gofmt`. Update both English and Chinese strings when changing UI text.
- Check the affected mode. Watch only queries metadata. Consumer acknowledges messages in a dedicated group after opt-in. Go tap leaves acknowledgments to the sending service.
- Use synthetic fixtures and screenshots. Keep credentials, connection details and real payloads out of commits.
- For dependency changes, update the relevant lock or checksum files. After building the frontend, regenerate third-party notices from the repository root with `python3 scripts/notices.py`.
