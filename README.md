<div align="center">

<img src="docs/assets/logo.svg" width="88" alt="memrc">

# memrc

### One long-term memory for all your agents

**Say it once. Every agent remembers.**<br>
A desktop app. One switch connects an agent, and switching it off puts everything back.<br>
Your API keys are encrypted, with a record of every use.<br>
Works with Claude Code, Codex, Gemini and more, and imports the memories and keys you already have.

[![Version](https://img.shields.io/github/v/release/zriyox/memrc?color=1d4e89&label=version)](https://github.com/zriyox/memrc/releases/latest)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-555)](https://github.com/zriyox/memrc/releases/latest)
[![Check](https://github.com/zriyox/memrc/actions/workflows/check.yml/badge.svg)](https://github.com/zriyox/memrc/actions/workflows/check.yml)
[![License](https://img.shields.io/github/license/zriyox/memrc?color=555)](LICENSE)
[![Stars](https://img.shields.io/github/stars/zriyox/memrc?style=flat&color=555)](https://github.com/zriyox/memrc/stargazers)

English | [简体中文](README.zh-CN.md)

**[Install](#install) · [Quick start](#quick-start) · [Features](#features) · [FAQ](#faq)**

</div>

![memrc, a desktop app that gives Claude Code, Codex and Gemini shared long-term memory](docs/assets/home.png)

memrc is an open-source, local-first app that gives AI coding agents such as Claude Code, Codex and Gemini CLI one **shared, persistent memory** and one place for **API keys**. Explain a rule, a decision or a mistake to one agent, and the others know it in their next session. Everything is stored in a SQLite database on your computer. There is no account and no cloud service.

## Why memrc

Using several AI coding tools side by side comes with a few problems:

| Problem | What memrc does |
|---|---|
| **Memory isn't shared.** Anything you explain to one tool has to be explained again to the next. | Every tool reads and writes the same memory. Save something in one and the others have it. |
| **Rules live in several places.** `CLAUDE.md`, `AGENTS.md` and `GEMINI.md` drift apart. | Each memory is stored once. Change it and the change applies everywhere. |
| **Context fills up.** Rule files keep growing and load in full every session. | Sessions start with titles only. The text is read when it's needed. |
| **Keys are hard to track.** They end up in chats, with no record of who used them or what for. | Keys are encrypted, their use is recorded, and they can be replaced in one place. |

## Features

**Shared memory**

- Works with Claude Code, Codex, Gemini CLI and Antigravity
- The AI saves, updates and archives memories during the conversation
- Imports the memories Claude Code and Codex already have
- Search across all projects, or make a memory global
- When you say something a saved memory is about, the AI is reminded of it by itself
- Every change is recorded and can be undone

**Teams**

- Run `memrc-server` on one computer, and colleagues' AIs share memories, documents, a map of the code and keys
- Only for the repositories you pick. Everything else stays on your computer
- Keys are encrypted before they leave. The server stores them and can't read them
- A colleague uses the team's keys only after someone who has them lets them in

**Key management**

- AES-256-GCM encryption. The AI works with parameter names, not values
- Records the tool, date, project, parameters and purpose of every use
- Finds files that still contain the old key when you replace one
- Imports keys from past Claude Code and Codex conversations, without duplicates
- Any number of parameters per service. Paste them all at once

**Setup and removal**

- One switch per tool. All changes are listed and backed up first
- Switch it off to restore your original settings

![Key management](docs/assets/keys.png)

## Install

Download the package for your system from [Releases](https://github.com/zriyox/memrc/releases/latest):

| System | Package |
|---|---|
| macOS 13+ (Apple silicon) | `memrc-macos-arm64.dmg` |
| macOS 13+ (Intel) | `memrc-macos-x64.dmg` |
| Windows 10/11 (x64) | `memrc-windows-x64-setup.exe` |
| Windows 11 (ARM) | `memrc-windows-arm64-setup.exe` |

- **macOS:** open the `.dmg` and drag memrc to Applications.
- **Windows:** run the installer and follow the steps.

> [!NOTE]
> If you see a security warning the first time: on macOS, open System Settings › Privacy & Security and click **Open Anyway**. On Windows, click **More info**, then **Run anyway**.

## Quick start

1. Open memrc and follow the setup guide.
2. Under Connections, switch on the tools you use and confirm the changes.
3. Start a new AI session. Shared memory is now available.

![Connecting Claude Code](docs/assets/connect.png)

> [!TIP]
> For Codex, also type `/hooks` in Codex and trust the two hooks from memrc.

Then talk to your AI as usual:

| You say | The AI |
|---|---|
| "Always use pnpm here." | Saves the rule, the reason and your words |
| "What's the deploy command?" | Looks it up before answering |
| "The deploy script is green now." | Updates the existing memory |
| "That's wrong, forget it." | Archives the memory. This can be undone |

<details>
<summary>Install from the command line</summary>

Requires Go 1.27 or later:

```bash
go install github.com/zriyox/memrc/cmd/memrc@latest
memrc setup
memrc link claude    # or codex, or gemini
```

To disconnect:

```bash
memrc unlink claude
```

</details>

## How it works

```mermaid
flowchart LR
  A[Claude Code] <--> M[(memrc<br>local database)]
  B[Codex] <--> M
  C[Gemini] <--> M
```

1. **A session starts.** A hook gives the AI the memory titles for the current project. However many are saved, this stays under 8,000 tokens.
2. **You say something.** If a saved memory is clearly about it, a hook reminds the AI: up to three at a time, each once a conversation. Mostly it says nothing.
3. **The AI works.** It reads the memories that apply, or searches all projects.
4. **Something gets decided.** The AI saves it, following the memrc skill.
5. **A key shows up.** memrc encrypts it and later passes it to the commands that need it.

## Teams

A team is one `memrc-server` that colleagues connect to. It's a single file, on the [releases page](https://github.com/zriyox/memrc/releases/latest) next to the app: `memrc-server-linux-x64`, `-linux-arm64`, `-macos-arm64`, `-macos-x64`, `-windows-x64.exe` and `-windows-arm64.exe`.

```bash
curl -L -o memrc-server https://github.com/zriyox/memrc/releases/latest/download/memrc-server-linux-x64
chmod +x memrc-server
./memrc-server        # prints the address colleagues connect to
```

1. Start it on a computer that stays on. In an office network that's all: it prints `http://<address>:8787`.
2. Everyone opens memrc, goes to **Team**, pastes the address, picks the repositories to share and says what they're called.
3. From then on, what an AI saves about a shared repository reaches the colleagues' AIs. What's about you or your computer stays with you.

To reach it from the internet, start it with `./memrc-server -public <address> -password <password>`. It makes its own certificate and prints one line for colleagues to paste.

> [!NOTE]
> Anyone who has the address, and the password if you set one, can join. Removing someone doesn't keep them from joining again with the same password, so change it when you do. Approving who joins is planned.

## Supported tools

| Tool | Status | Files changed |
|---|---|---|
| Claude Code | Supported | `settings.json`, `CLAUDE.md` and `skills/memrc` in `~/.claude` |
| Codex | Supported | `config.toml`, `hooks.json`, `AGENTS.md` and `skills/memrc` in `~/.codex` |
| Gemini CLI | Supported | `settings.json`, `GEMINI.md` and `skills/memrc` in `~/.gemini` |
| Antigravity | Experimental | `config/hooks.json`, `GEMINI.md` and `config/skills/memrc` in `~/.gemini` |

memrc only appends to `CLAUDE.md`, `AGENTS.md` and `GEMINI.md`. Existing content is not modified.

## Privacy and security

- **Local storage.** Memories and keys are kept in `~/.memrc/memrc.db`. No account is needed, and memrc uploads nothing. The app asks GitHub for new versions once a day, which can be switched off under Connections.
- **Teams are your own server.** Only if you join one does anything leave your computer, and then only what's about the repositories you picked, to the server your team runs. Keys go there encrypted.
- **No background processes.** Nothing keeps running after you close the window.
- **Encryption.** Keys are encrypted with AES-256-GCM. The master key is stored separately in `~/.config/memrc/key`, readable only by you.
- **Scope.** Encryption protects a leaked database file. It does not protect against someone logged in to your account.

> [!IMPORTANT]
> Memories the AI reads become part of the conversation and are sent to its provider. The same goes for keys pasted into a chat, so replace those.

## FAQ

### How do I share memory between Claude Code and Codex?

Install memrc, switch on Claude Code and Codex under Connections, and start a new session. From then on they read and write the same memory.

### How is this different from CLAUDE.md and AGENTS.md?

You maintain `CLAUDE.md` and `AGENTS.md` by hand, they load in full every session, and each tool reads only its own. With memrc, agents save and update memories themselves, sessions start with titles only, and every agent shares them. You can use both.

### Do I need to set up an MCP server?

No. memrc connects through hooks and a skill. Flip a switch and it works.

### How much context does it use?

A session starts with titles only: at most 8,000 tokens, however many memories there are. In our own use, 181 memories took 3,600. While you work, a reminder adds a few hundred tokens now and then, and a memory comes up once per conversation. The rest is read when it's needed.

### What happens to the memories my agent already has?

They stay where they are. Connecting an agent turns off its built-in memory and leaves the files alone. Disconnecting turns it back on.

### Does it work with AI chats in the browser?

No. memrc works with agents that run on your computer, not with claude.ai, chatgpt.com or gemini.google.com.

### Is there a Windows or Linux version?

Windows is supported. Linux is not yet.

### How do I update it?

When a new version is out, an update button appears at the bottom left of the app. It downloads the update, checks its signature and restarts. Nothing is updated without your confirmation.

### How do I uninstall it?

Switch everything off under Connections, then delete `memrc.app`, or uninstall it in Settings on Windows. To remove your data as well, delete `~/.memrc` and `~/.config/memrc`.

## Build from source

Requires Go 1.27, Node.js 22 and pnpm.

```bash
git clone https://github.com/zriyox/memrc.git
cd memrc
scripts/build-app.sh
```

The app is built to `dist/memrc.app`.

## Contributing

Issues and pull requests are welcome. Please read the [contributing guide](CONTRIBUTING.md) first. For security issues, see the [security policy](SECURITY.md).

## Star history

<a href="https://star-history.com/#zriyox/memrc&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=zriyox/memrc&type=Date&theme=dark">
    <img src="https://api.star-history.com/svg?repos=zriyox/memrc&type=Date" width="640" alt="Star History">
  </picture>
</a>

## License

[MIT](LICENSE)
