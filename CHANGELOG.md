# Changelog

Every version says what's new in English and in Chinese. The app shows its users the one they read.

## 0.2.9

- Running sessions stay in sync on the same computer. Add, change or archive a memory in one window or in the app, and another open session hears about it on your next message.
- Duplicate checking catches superseded notes even in long Chinese titles. When a new decision replaces an older one, agents are pointed to the existing entry to update instead of leaving two conflicting notes behind.
- Feedback rules come first when a session starts, so a busy project with hundreds of notes never pushes your corrections out of view. A single runaway session that saves many notes in a row keeps extras searchable on demand rather than crowding every future startup.
- Sessions start reliably when a team server is offline, even in personal repositories that aren't shared with the team.

### 中文

- 同一台电脑上并行开的多个会话能同步记忆了。在一个窗口或客户端里新增、修改或归档了记忆，另一个开着的会话在你下次发消息时就会自动收到提醒。
- 长标题的中文记忆更容易识别出重复和改口了。新决定推翻旧说法时，会找出原来的那条让 AI 直接更新，不再留下两条互相矛盾的记忆。
- 会话开始时优先展示你纠正过的规则，项目里攒了几百条笔记也不会把早期的纠错挤出视野；单次长对话连写太多笔记时，超出的部分转为按需检索，不再塞满每次开局。
- 团队服务器连不上时，在没加入团队的个人仓库里开新会话也不会再连续等待超时了。

## 0.2.8

- The team page opens right away when there are many map pages. Before, each page was checked against the code one by one, which could take tens of seconds. Searching the team is quick again too.

### 中文

- 团队页有再多地图页面也很快就打开了。以前是一张张对照代码检查，共享仓库多的时候点一下要等几十秒；团队搜索也重新变快了。

## 0.2.7

- The app opens again for anyone who saw "this data was written by a newer memrc". Nothing was lost: the app had only refused to open the data.

### 中文

- 修好了打开时提示「数据是新版 memrc 写的，请升级」的问题。数据没有丢，之前只是 app 不肯打开。

## 0.2.6

- What you say brings up the right memory far more often. memrc used to look at titles only. Now it weighs what a memory says too, so one comes up even when you ask in other words.
- It works in long messages. With a log or a page of code pasted in, your question used to drown. Now each sentence is looked up by itself.
- Less that's beside the point. Everyday words no longer count, so "just give me the version that runs" doesn't bring up something unrelated. A memory that only may fit is named by its title.
- Agents save memories that are easier to find: with the other words someone would search with, in Chinese and English.
- A new memory holds up to 3,000 characters. A longer one has to be split. What you have already stays as it is.
- When a similar memory exists, memrc says which project it's from, so an agent doesn't change another project's by mistake.

### 中文

- 你说的话更容易带出对的记忆了。以前只看标题，现在连内容一起看，换个说法问也能想起来。
- 长消息也管用。以前贴一段日志或代码，真正的问题就被淹没了；现在一句一句分开找。
- 不相关的少了。日常用语不再算数，说一句「直接给能跑的版本」不会再带出无关的记忆；拿不准的只列标题。
- AI 存的记忆更好找：会顺手写上别人可能用来搜的其他说法，中英文都有。
- 新记忆最多 3000 字，更长的要拆开存。已有的记忆不受影响。
- 发现相似记忆时会说明它来自哪个项目，免得 AI 误改了别的项目的。

## 0.2.5

- Everyone in the team can use the keys it shares. Nobody has to say yes any more: a colleague who joins gets them a few seconds after anyone who has them has memrc on. Someone taken out of the team gets nothing new, as before. The values still never reach the server.

### 中文

- 团队共享的密钥，团队里每个人都能用，不用再等谁同意：新同事加入后，只要有一位已经能用的同事开着 memrc，几秒内就能用。被移出团队的人照旧拿不到新的。密钥值照旧不经过服务器。

## 0.2.4

- Memories with paths in them reach the team. Before, a path like /Users/Ann/… or C:\Users\Ann\… kept a memory from being shared at all. Now a file in a repository the team shares goes out as ${repo:owner/name}/path, with forward slashes, and each colleague reads it in their own folder, Mac or Windows. Other paths go out from home on (~/…), so nobody's user name goes along. What you shared before is checked once and sent again if it had folders in it.
- Sharing brings the repository in if no session did. A slow line or a fresh computer no longer keeps what the agent shares on that computer.
- The memories page has what's yours alone. What the team shares, yours or a colleague's, is on the team page, which can show one person's.
- What's shared but not on the team's server yet says so.
- Put away is called Hide.
- A new version pops up as soon as there is one. memrc asks GitHub every hour; a build made from the source doesn't ask by itself.

### 中文

- 带路径的记忆能分享给团队了。以前只要有 /Users/某人/… 或 C:\Users\某人\… 这样的路径，整条记忆都不分享。现在团队共享仓库里的文件写成 ${repo:仓库}/路径（统一用 /），每个同事收到时换成自己电脑上的目录，Mac、Windows 都一样；别的路径从个人目录开始写（~/…），用户名不外传。以前分享过、带了目录的，会检查一次并重新发。
- 分享时仓库还没接上，就当场接上。网慢或刚装好的电脑，AI 分享的东西不会再只留在本机。
- 「记忆」页只放你自己的；团队共享的（你的、同事的）都在「团队」页，可以按人看。
- 分享了但还没发到团队服务器的，会标「待发送」。
- 「收起」改叫「隐藏」。
- 有新版就弹窗，每小时去 GitHub 看一次；自己从源码编的版本不会自己去查。

## 0.2.3

- A search shows eight results instead of five, and says so when more matched, with the command that shows them. The one that was wanted is often just past the first few.

### 中文

- 搜索默认显示 8 条（原来 5 条）；后面还有匹配的时候会提示，并给出查看剩下的命令。要找的那条常常就排在前几条之后。

## 0.2.2

- Repositories the team shares come in by themselves: when you join, when the app starts, and every ten minutes after. A session that brings one in gets the time it needs, on Windows too.
- A team memory an AI read is marked as the team's on the home page and in activity. So is one that's open.
- Sharing a memory never moves it to another project.
- A team page written offline that someone else changed first is kept beside theirs.
- Sharing a project again doesn't write over what you changed meanwhile. It's set aside for you to settle.
- A team with dozens of very long memories no longer leaves newcomers stuck while syncing. Needs memrc-server 0.2.2.
- A server can't reach a private memory by calling something by its number.

### 中文

- 团队共享的仓库会自己接上：加入时、打开客户端时、之后每 10 分钟查一次。AI 开会话时第一次接上仓库也给足了时间，Windows 上也一样。
- AI 用到的团队记忆，在首页和动态里会带「团队」标记。打开的记忆也会。
- 分享记忆不会再把它挪到别的项目。
- 离线写的团队文档，如果别人先改了，你写的会另存一份放在旁边，不会丢。
- 重新共享一个项目，不会覆盖你这期间改过的内容，会放到一边等你决定。
- 团队里有几十条很长的记忆时，新加入的人同步不会再卡住。需要 memrc-server 0.2.2。
- 服务器不能再用编号指到你的私有记忆。

## 0.2.1

- Team documents show their tables, with headings of different sizes. Wide tables use the whole page.
- The team's contents fold by repository, then by docs, code map, keys and memories. What's for the whole team, whatever the repository, comes first.
- The home page says what happened lately: what was saved, and which AI read what.
- Memories the team shares are marked on the home page, in the activity list, in the memories list and in search.
- Pages use the room a wide window gives them.
- On Windows, no console window pops up any more while the app works with a team.
- A colleague whose AI was just in touch counts as here, even with the window closed. Needs memrc-server 0.2.1.
- A memory with a long title no longer comes up just because it shares a few words with what you said.
- "Your code doesn't have this change" now names the branch you're on.

### 中文

- 团队文档里的表格能正常显示了，各级标题大小分明。宽表格会用到整页的宽度。
- 团队目录按仓库折叠，里面再分文档、代码地图、密钥、记忆。不分仓库、全团队都看得到的「团队全局记忆」排在最上面。
- 首页改成「最近状态」：刚记住了什么，哪个 AI 用到了哪条。
- 共享给团队的记忆，在首页、动态、记忆列表和搜索里都有「团队」标记。
- 窗口拉宽，页面会跟着用上多出来的地方。
- Windows 上，客户端处理团队相关的事时不再弹黑窗口。
- 同事的 AI 刚来过，就算他在线，窗口关着也一样。需要 memrc-server 0.2.1。
- 标题很长的记忆，不会再因为碰巧对上几个词就被提醒。
- 「你的代码里没有这个改动」会写明你现在在哪个分支。

## 0.2.0

- Memories read like documents: contents on the left, the text on the right.
- Search finds other forms of a word and ignores filler words.
- After an update, your AIs get the new instructions by themselves. The app also no longer says something's wrong.
- What's new is in your language.
- Search shows why it found something: the words light up, also inside the text. Half a word is enough, and the arrow keys work.
- Teams: run memrc-server on one computer, and colleagues' AIs share memories, documents, keys and a map of the code. Only for the projects you pick.
- `memrc doc` reads and writes the team's documents and its code map.
- Keys read like documents, too, sorted into APIs, SSH and databases. Paste anything to add one.
- When you say something a saved memory is clearly about, your AI is reminded of it, up to three, each once a conversation. Only when the title fits: better nothing than something beside the point.
- When a long conversation is made shorter, your AI is told again what it was reminded of. In Claude Code, Codex and Gemini CLI.
- Taking a memory back from the team no longer puts it away.
- A key a colleague shares can't change how your programs run: fields named like `PATH` or `NODE_OPTIONS` are refused.
- `memrc secret allow` takes the code a colleague's memrc shows, not their name. Anyone can pick a name.
- A password typed for one team's address is never sent to another, and never shows in another box.
- What you're typing into a team document survives the page reloading underneath.
- Unlinking Claude works even if Claude had never remembered anything.
- `memrc-server` is on the releases page for Linux, macOS and Windows. No need to build it.

### 中文

- 记忆页改得像文档：左边目录，右边正文。
- 搜索更准：词的变化也能搜到，口水词不算。
- 更新之后，AI 那边的说明会自动换成新的，也不会再误报出错。
- 更新说明有中文了。
- 搜索会标明搜到了什么：对上的字标亮，正文里的也显示出来。词打一半也能搜，↑↓ 能选。
- 团队：找一台电脑跑 memrc-server，同事的 AI 就共用记忆、文档、密钥和代码地图。只共享你勾的项目。
- `memrc doc` 看、写团队的文档和代码地图。
- 密钥页也改得像文档，按接口、SSH、数据库分。加密钥粘进去就行。
- 你说的话明显跟哪条记忆有关，就提醒 AI 一下：最多 3 条，一次对话里每条只提一次。只看标题对不对得上，宁可不提，也不塞无关的。
- 对话太长被压缩之后，会把之前提醒过的记忆再告诉 AI 一遍。Claude Code、Codex、Gemini CLI 都支持。
- 把记忆从团队收回，不会再把它收起来了。
- 同事分享的密钥改不了你电脑上程序的运行方式：字段名是 `PATH`、`NODE_OPTIONS` 这类的会被拒绝。
- `memrc secret allow` 改成填同事 memrc 上显示的那串代码，不再认名字。名字谁都能起。
- 给一个团队地址输的密码，不会发到别的地址，也不会出现在别的输入框里。
- 正在写的团队文档，页面在后面刷新也不会丢。
- Claude 从没存过记忆的人，也能正常退出 Claude 接入了。
- `memrc-server` 放到发布页了，Linux、macOS、Windows 都有，不用自己编译。

## 0.1.2

- On Windows, the app showed sample data instead of yours. If you have 0.1.0 there, please download this one: it can't update itself.
- See which memories your AIs read, where and when. Click "Used this week".
- What Codex reads counts as used, too.
- It says Memrc under the icon.

### 中文

- Windows 上显示的是示例数据，不是你的，修好了。如果装的是 0.1.0，请重新下载这一版，它自己更新不了。
- 能看到 AI 读了哪些记忆、在哪读的、什么时候。点「这周用过」。
- Codex 读的也算用过。
- 图标下面的名字改成了 Memrc。

## 0.1.0

The first release.

- Claude Code, Codex and Gemini share one memory.
- Keys pasted into a chat are encrypted, and you can see what they were used for.
- An app for Mac and Windows, in English and Chinese, that tells you about new versions.

### 中文

第一版。

- Claude Code、Codex、Gemini 共用一份记忆。
- 聊天里贴的密钥会加密存起来，用在哪都能查到。
- Mac 和 Windows 客户端，中英文，有新版会告诉你。
