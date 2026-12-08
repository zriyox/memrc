<div align="center">

<img src="docs/assets/logo.svg" width="88" alt="memrc">

# memrc

### 一份长期记忆，所有 Agent 共用

**说过一次，每个 Agent 都记得。**<br>
桌面软件，一个开关接入，关闭即还原；密钥加密保管，用在哪都查得到。<br>
支持 Claude Code、Codex、Gemini 等，已有的记忆和密钥可一键导入。

[![Version](https://img.shields.io/github/v/release/zriyox/memrc?color=1d4e89&label=version)](https://github.com/zriyox/memrc/releases/latest)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-555)](https://github.com/zriyox/memrc/releases/latest)
[![Check](https://github.com/zriyox/memrc/actions/workflows/check.yml/badge.svg)](https://github.com/zriyox/memrc/actions/workflows/check.yml)
[![License](https://img.shields.io/github/license/zriyox/memrc?color=555)](LICENSE)
[![Stars](https://img.shields.io/github/stars/zriyox/memrc?style=flat&color=555)](https://github.com/zriyox/memrc/stargazers)

[English](README.md) | 简体中文

**[下载安装](#安装) · [快速开始](#快速开始) · [功能特性](#功能特性) · [常见问题](#常见问题)**

</div>

![memrc：Claude Code、Codex、Gemini 共享长期记忆的桌面应用](docs/assets/home.zh-CN.png)

memrc 是一款开源的本地应用，为 Claude Code、Codex 和 Gemini CLI 等 AI 编程 Agent 提供**共享的长期记忆**和**密钥管理**。在一个 Agent 中说明过的要求、决定和踩过的坑，其他 Agent 在新会话中即可直接使用。所有数据保存在本机的 SQLite 数据库中，无需账号和云服务。

## 为什么使用 memrc

同时使用多个 AI 编程工具时，通常会遇到以下问题：

| 问题 | memrc 的解决方式 |
|---|---|
| **记忆不互通**：在一个工具中说明过的要求和决定，其他工具无从得知，切换后需要重新说明。 | 所有工具读写同一份记忆，在任意工具中保存的内容，其他工具均可使用。 |
| **规则重复维护**：`CLAUDE.md`、`AGENTS.md`、`GEMINI.md` 相互独立，内容容易不一致。 | 记忆只保存一份，修改后对所有工具生效。 |
| **上下文占用过高**：规则文件不断变长，每次会话都需要完整加载。 | 会话开始时仅加载标题，正文按需读取。 |
| **密钥难以管理**：密钥散落在对话中，无法确认使用者和用途，更换时难以评估影响。 | 密钥加密存储，自动记录使用情况，支持统一更换。 |

## 功能特性

**记忆共享**

- 支持 Claude Code、Codex、Gemini CLI 和 Antigravity
- AI 在对话中自动保存、更新和归档记忆，无需手动操作
- 支持导入 Claude Code 和 Codex 已有的记忆
- 支持跨项目检索，也可将记忆设为全局生效
- 你说的话与某条记忆明显相关时，会自动提醒 AI
- 所有变更均有记录，可随时撤销

**团队**

- 在一台电脑上运行 `memrc-server`，同事的 AI 即可共用记忆、文档、代码地图和密钥
- 只共享你勾选的仓库，其余内容仍只保存在本机
- 密钥在离开本机前加密，服务器只负责保存，无法读取
- 同事需由已有权限的人同意后，才能使用团队密钥

**密钥管理**

- 使用 AES-256-GCM 加密，AI 仅通过参数名调用密钥
- 记录每次使用的工具、时间、项目、参数和用途
- 更换密钥时，自动查找仍在使用旧密钥的文件
- 支持从 Claude Code 和 Codex 的历史对话中导入密钥，自动去重
- 支持为同一服务保存多个参数，可批量粘贴

**接入与还原**

- 通过开关接入，修改前列出全部文件并自动备份
- 关闭开关即可恢复原有配置

![密钥管理](docs/assets/keys.zh-CN.png)

## 安装

前往 [Releases](https://github.com/zriyox/memrc/releases/latest) 下载对应的安装包：

| 系统 | 安装包 |
|---|---|
| macOS 13+（Apple 芯片） | `memrc-macos-arm64.dmg` |
| macOS 13+（Intel） | `memrc-macos-x64.dmg` |
| Windows 10/11（x64） | `memrc-windows-x64-setup.exe` |
| Windows 11（ARM） | `memrc-windows-arm64-setup.exe` |

- **macOS**：打开 `.dmg`，将 memrc 拖入「应用程序」文件夹。
- **Windows**：运行安装程序，按照提示完成安装。

> [!NOTE]
> 首次打开时如出现安全提示：macOS 请前往「系统设置 › 隐私与安全性」，点击「仍要打开」；Windows 请点击「更多信息 › 仍要运行」。

## 快速开始

1. 打开 memrc，按照引导完成初始设置。
2. 在「连接」页面打开需要接入的 AI，确认修改内容后生效。
3. 新建一个 AI 会话，即可使用共享记忆。

![接入 Claude Code](docs/assets/connect.zh-CN.png)

> [!TIP]
> 接入 Codex 后，需要在 Codex 中输入 `/hooks`，并信任 memrc 的两个钩子。

接入后按照平时的方式与 AI 对话即可：

| 对话内容 | AI 的处理 |
|---|---|
| 「以后都用 pnpm」 | 保存规则、原因和原话 |
| 「发布命令是什么？」 | 检索记忆后回答 |
| 「发布脚本改成 green 了」 | 更新已有记忆 |
| 「这条记错了，忘掉」 | 归档该记忆，可撤销 |

<details>
<summary>使用命令行安装</summary>

需要 Go 1.27 或更高版本：

```bash
go install github.com/zriyox/memrc/cmd/memrc@latest
memrc setup
memrc link claude    # 可选：claude、codex、gemini
```

取消接入：

```bash
memrc unlink claude
```

</details>

## 工作原理

```mermaid
flowchart LR
  A[Claude Code] <--> M[(memrc<br>本地数据库)]
  B[Codex] <--> M
  C[Gemini] <--> M
```

1. **会话开始**：钩子向 AI 提供当前项目的记忆标题。无论保存多少条，加载内容都不超过 8,000 token。
2. **用户发言**：某条记忆与这句话明显相关时，钩子会提醒 AI，每次最多 3 条，同一条在一次对话中只提醒一次。多数时候不提醒。
3. **处理任务**：AI 根据标题读取相关正文，或在全部项目中检索。
4. **保存记忆**：用户提出要求或作出决定时，AI 通过 Skill 保存记忆。
5. **识别密钥**：检测到密钥时加密保存，后续由 memrc 代为传递给所需的命令。

## 团队

一个团队对应一台 `memrc-server`，同事都连接到它。它只有一个文件，和客户端一起放在[发布页](https://github.com/zriyox/memrc/releases/latest)：`memrc-server-linux-x64`、`-linux-arm64`、`-macos-arm64`、`-macos-x64`、`-windows-x64.exe`、`-windows-arm64.exe`。

```bash
curl -L -o memrc-server https://github.com/zriyox/memrc/releases/latest/download/memrc-server-linux-x64
chmod +x memrc-server
./memrc-server        # 启动后会打印同事要填的地址
```

1. 在一台长期开机的电脑上启动。内网使用无需其他配置，它会打印 `http://<地址>:8787`。
2. 每位同事打开 memrc，进入「团队」，粘贴地址，勾选要共享的仓库，填写自己的称呼。
3. 此后，AI 保存的与共享仓库有关的内容会同步给同事的 AI；与个人或本机有关的内容仍只保存在本机。

需要从公网访问时，使用 `./memrc-server -public <地址> -password <密码>` 启动。它会自行生成证书，并打印一行内容供同事粘贴。

> [!NOTE]
> 知道地址（以及密码，如已设置）的人都可以加入。移除成员后，对方仍可用原密码重新加入，移除时请同时更换密码。加入审批功能在计划中。

## 支持的工具

| 工具 | 状态 | 修改的文件 |
|---|---|---|
| Claude Code | 支持 | `~/.claude` 下的 `settings.json`、`CLAUDE.md`、`skills/memrc` |
| Codex | 支持 | `~/.codex` 下的 `config.toml`、`hooks.json`、`AGENTS.md`、`skills/memrc` |
| Gemini CLI | 支持 | `~/.gemini` 下的 `settings.json`、`GEMINI.md`、`skills/memrc` |
| Antigravity | 实验性 | `~/.gemini` 下的 `config/hooks.json`、`GEMINI.md`、`config/skills/memrc` |

`CLAUDE.md`、`AGENTS.md` 和 `GEMINI.md` 仅在末尾追加内容，原有内容不会改动。

## 隐私与安全

- **本地存储**：记忆和密钥保存在 `~/.memrc/memrc.db`，无需注册账号，memrc 不会上传任何数据。客户端每天仅向 GitHub 查询一次新版本，可在「连接」页面关闭。
- **团队使用自建服务器**：只有加入团队后才会有数据离开本机，且仅限所勾选仓库的相关内容，发送到团队自己运行的服务器。密钥以密文传输和保存。
- **无后台进程**：关闭窗口后不会保留任何常驻程序。
- **加密保护**：密钥使用 AES-256-GCM 加密，主密钥单独存放于 `~/.config/memrc/key`，仅当前用户可读。
- **安全边界**：加密可防范数据库文件泄露，无法防范已登录本机账户的使用者。

> [!IMPORTANT]
> AI 读取的记忆会作为对话内容发送至对应的 AI 服务商。在对话中直接发送的密钥同样会被服务商接收，建议及时更换。

## 常见问题

### 如何让 Claude Code 和 Codex 共享记忆？

安装 memrc，在「连接」页面打开 Claude Code 和 Codex 的开关，然后新建会话。此后两者读写同一份记忆。

### 与 CLAUDE.md、AGENTS.md 有什么区别？

`CLAUDE.md` 和 `AGENTS.md` 需要手动维护，每次会话完整加载，且各工具只读取自己的文件。memrc 由 Agent 自动保存和更新，会话开始时只加载标题，所有 Agent 共用。两者可以同时使用。

### 需要配置 MCP 吗？

不需要。memrc 通过钩子和 Skill 接入，打开开关即可。

### 会占用多少上下文？

会话开始时只加载标题，无论有多少条记忆都不超过 8,000 token；我们自己使用时，181 条记忆约占 3,600。对话过程中，提醒偶尔会增加几百 token，同一条记忆在一次对话中只出现一次。正文按需读取。

### 接入后会影响原有的记忆吗？

不会。接入后，Agent 自带的记忆功能会关闭，原有记忆文件保留不变；取消接入后恢复使用。

### 支持网页版 AI 吗？

不支持。memrc 仅适用于在本机运行的 Agent，不适用于 claude.ai、chatgpt.com 和 gemini.google.com。

### 支持 Windows 和 Linux 吗？

支持 Windows，暂不支持 Linux。

### 如何更新？

有新版本时，客户端左下角会出现更新按钮，点击后自动下载、校验签名并重新启动。不会在未经确认的情况下更新。

### 如何卸载？

在「连接」页面关闭所有开关，然后删除 `memrc.app`（Windows 在系统设置中卸载）。如需同时清除数据，请删除 `~/.memrc` 和 `~/.config/memrc`。

## 从源码构建

环境要求：Go 1.27、Node.js 22、pnpm。

```bash
git clone https://github.com/zriyox/memrc.git
cd memrc
scripts/build-app.sh
```

构建产物位于 `dist/memrc.app`。

## 参与贡献

欢迎提交 Issue 和 Pull Request。提交前请阅读[贡献指南](CONTRIBUTING.md)，安全问题请参考[安全策略](SECURITY.md)。

## Star 趋势

<a href="https://star-history.com/#zriyox/memrc&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=zriyox/memrc&type=Date&theme=dark">
    <img src="https://api.star-history.com/svg?repos=zriyox/memrc&type=Date" width="640" alt="Star History">
  </picture>
</a>

## 许可证

[MIT](LICENSE)
