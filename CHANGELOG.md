# Changelog

## Unreleased

- Fix macOS packaging on Xcode versions that require the input file before the architecture list.

## 0.1.0

First public preview of MQScope.

- Inspect local sample events, correlate messages by key, and search the in-memory stream.
- Watch RocketMQ 5.x topic routes and available queue end offsets without joining a consumer group.
- Use a dedicated consumer group for live message delivery with explicit acknowledgment consent.
- Preview events from a local Go service on macOS or Linux using the optional Go tap package.
- Switch between English and Simplified Chinese. Save connection settings without credentials.
- Build the macOS app locally with Make. Run the same tests on macOS and Linux in GitHub Actions.

The macOS package uses ad hoc signing. Managed broker compatibility still needs verification against each deployment.
