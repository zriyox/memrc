# Security

## Reporting a problem

Don't open a public issue. Use **Security → Report a vulnerability** on this repository.

Leave real keys out of the report.

## What counts

- A key value showing up anywhere it shouldn't: logs, errors, files, command arguments, exports.
- memrc changing a file it didn't list first.
- Settings that don't come back after you turn an agent off.
- An update that installs without memrc's signature.

## What memrc doesn't protect against

- Someone who can log in to your computer. They can read both the database and the encryption key.
- An agent set on getting a key. It can run commands, so it will find a way.
- The AI provider. A key pasted into a chat has already been sent.
