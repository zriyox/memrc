# Contributing

Issues and pull requests are welcome in English or Chinese. 中文也可以。

## Before you start

Small fix? Send the pull request. Anything bigger, open an issue first so you don't spend a weekend on something that won't fit.

Then read [AGENTS.md](AGENTS.md). It has the rules for code, tests and commits, and it applies to people as much as to AIs.

## Sending a change

1. Fork the repo and make a branch.
2. Make one change. Add a test if it changes what memrc does.
3. Run `scripts/check.sh`.
4. Open a pull request and say what you tested.

## Using AI

Go ahead. You're responsible for what you send, so read it first, and be ready to explain it.

## Please don't send

- Real memories, chats or keys, even in a bug report. Make up an example.
- Formatting changes mixed in with a fix.
- A new dependency nobody has talked about.

## Releases

Versions follow [SemVer](https://semver.org). Until 1.0, a minor version may break things, and [CHANGELOG.md](CHANGELOG.md) will say so.
