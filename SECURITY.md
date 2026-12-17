# Reporting a security issue

Keep suspected vulnerabilities private. Examples include credential exposure, unexpected connections to other hosts, acknowledgments without consent and access to another user's Go tap socket.

## Find a private channel

1. If the repository's **Security** tab offers **Report a vulnerability**, use that form.
2. Otherwise, use a private reporting address published by a maintainer.
3. If neither is available, ask only for a private contact in a public issue. A suitable message is “Where can I send a confidential report?” Keep the title equally generic.

Keep technical details, screenshots, logs and patches out of public issues, pull requests and discussions.

## What to share privately

Include the affected version or commit, platform, mode, expected behavior and potential impact. Describe the smallest reproduction using synthetic data and an environment you control. Include any workaround you have verified.

Even in a private report, omit credentials, tokens, private keys, real endpoints, socket paths and customer messages. If a credential was exposed, revoke or rotate it through the issuing service.
