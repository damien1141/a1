<div align="center">

<img src="assets/A1-ICON.svg" width="96" alt="A1">

# A1 v3.0.0

**一个二进制，所有模型，跟得上你的 harness。**

精简的 Go 代理框架，面向真实开发与真实对话。Claude Code 风格的工具循环（规划、调用、风险门控、验证），配合基于折叠的上下文管理，让会话连续工作数小时而不死于截断。双前端：极速终端 UI 与完整 Web GUI。一次 `git clone` 加 `make build` 即可开跑。

约 134k 行 Go 代码（含测试 244k 行）。单个 48MB 静态二进制，Web GUI 内嵌其中。刻意保持极少的直接依赖，没有运行时膨胀。

[English](README.md) · [中文](README.zh-CN.md)

</div>

---

## 截图

| 终端 UI | Web GUI |
| :--- | :--- |
| ![TUI](assets/TUI.png) | ![Web GUI](assets/WEB_GUI.png) |

---

## 为什么选 A1

大多数框架让你二选一：要么能力强的代理，要么可控的代理。A1 拒绝这个取舍。

**别的 harness 停下时，它还在工作。** 基于折叠的压缩配增长门控：只有当上下文窗口真正承压 且 真正在增长时才压缩。短暂峰值不烧 token。40 个文件的重构、一整天的 TDD、一场马拉松式聊天：第二天早晨会话还在原处，一条命令即可恢复。

**它把每个工具都给模型，再赢得信任。** 19 个内置工具覆盖 shell、文件、多平面搜索、深度研究 fetch、真实浏览器、单一 `code` 工具里的 19 种代码分析模式、语义向量搜索、测试、密钥、文档。风险由 APPA 风格实时权限模式处理（interactive、readonly、autopilot、headless-strict），无需重启即可循环切换；`permission` 工具让代理自检信任等级。能力优先，控制次之：上下文便宜，能力昂贵，冷门工具被触发时为整个工具面买单。

**它在要紧处够快。** 精简系统提示约 2.8k token，工具 schema 约 3.7k，热路径 99% 提示缓存命中，处处流式。模型把预算花在你的问题上，而不是重读臃肿的 harness。

**它说你的技术栈。** GPT、Claude、Gemini、DeepSeek、Kimi、GLM、Kilo 以及任何 OpenAI 兼容端点：name 加 api_key 就够，预设自动补齐其余。子代理并行探索，人格带每人格记忆与运行时覆盖，42 个技能按需加载，PXB 子进程扩展，MCP 元工具永不把原始 schema 压给模型。

**它在你的聊天软件里与你相见。** 同一引擎驱动终端 UI、Web GUI，并桥接 Matrix、stoat.chat 与 Discord。从手机上给 harness 发消息，用 y/n 审批，用 `!stop` 与 `!new` 操控，重启后对话延续。房间即信任边界，代理还是同一个代理。

**它对工作诚实。** `diagnostics` 工具用 `go vet` 与 `go build` 做类型检查并指名文件与行号；`multi_edit` 工具先在内存中验证每个编辑，全部通过才落盘；清单行把 TODO.md 渲染为实时进度，并在清单落后时代码仍在前进时发出警告。Harness 展示它做了什么，而不是它打算做什么。

---

## 快速开始

```sh
git clone https://github.com/damien1141/a1 && cd a1
make build          # 生成 ./a1
make install        # 构建并安装到 $GOBIN
```

```sh
a1 config           # 选择模型（打开配置编辑器）
a1 run -p "fix the failing test in internal/tools"
a1                  # TUI
a1 web              # Web GUI，监听 http://127.0.0.1:9001
a1 matrix           # 把一个 Matrix 房间桥接到聊天会话（见 doc/matrix.md）
a1 stoat            # 把一个 stoat.chat 频道桥接到聊天会话（见 doc/stoat.md）
a1 discord          # 把一个 Discord 频道桥接到聊天会话（见 doc/discord.md）
```

首次启动时，a1 会创建 `~/.a1/{bin,skills,extensions,session,personas,jobs}`。搜索二进制（`fd`、`rg`）缺失时会自动下载到 `~/.a1/bin`。

模型在 `~/.a1/config.yaml` 中配置，每个条目带显式 `api` 字段（`OpenAI` | `OpenAIResponses` | `Anthropic` | `Gemini`）。内置预设覆盖当前 GPT、DeepSeek、Gemini、Kimi、GLM、Kilo 模型。只需 name 加 api_key，base URL、上下文窗口、图片支持、thinking 默认值自动填充。详见 [doc/models.md](doc/models.md)。

```yaml
models:
  - name: deepseek-flash
    api_key: sk-...
    default: true
```

---

## 包含什么

**代理内核**（`internal/agent`）：流式执行器，带 5-gate 认知循环、99% 缓存命中、子代理（`agent_spawn` / `agent_wait`）、以及编码"证据优先、完成前必验证"原则的精简系统提示（约 2.8k token）。

**19 个内置工具**（估算 schema 共约 3.7k token）：`bash`、`read`、`write`、`search`、`fetch`、`browser`（+ 原子化 `browser_navigate` / `browser_interact` / `browser_read`）、`code`（一个工具 19 种代码分析模式）、`context`、`document`、`docsync`、`vector_search`、`test`、`secret`、`ask_user`、`permission`、`list_skills`。多平面 `search`（rg + graph + fd，自动排序）、深度研究 `fetch`（多 URL、元数据、大纲、锚文本链接）、以及带 favicon 来源药丸的 DDG-Lite 查询路由。

**人格（Personas）**（`internal/persona`）：性格档案，带每人格 SQLite 语义记忆、提示注入、头像、以及每人格运行时覆盖：模型、权限模式、记忆开关。切换人格会在会话中途重新定向整个代理栈。

**记忆**（`internal/memstore`）：每人格语义记忆，Ollama embedding：入口每回合注入相关记忆，出口在后台整理新记忆。按激活度评分检索，绝不用原始余弦相似度。

**权限**（`internal/permission`）：APPA 风格实时模式循环：`interactive`、`readonly`、`autopilot`、`headless-strict`。`permission` 工具让代理能自检信任等级。切换模式无需重启。

**上下文管理**：基于折叠的压缩配增长门控：只有当上下文超过窗口的地板比例 且 自上次压缩以来真实增长时才触发压缩，短暂峰值不会浪费 token。KEEP/DROP 原则内嵌于压缩提示。

**Web GUI**（`internal/webserver` + `web/`）：内嵌于二进制的 Preact + Vite 前端：以组件仪表盘为落地页（GitHub 风格的使用热力图、置顶会话、个人三件套：月历网格式 .ics 日历（含 RRULE 展开）、看板、多账户邮件阅读器（本地 Maildir 与远程 IMAP 服务器皆可，账户与应用密码可直接在应用内配置：新增/编辑/连通性测试，只动钥匙串、不动信件），由单一 `personal.enabled` 开关加逐模型读写授权把关）、分屏文件浏览器（全系统导航、预览与编辑均有精简内置的语法高亮、`A1_FILES` 熔断开关）、SSE 流式聊天、历史会话回放、带头像上传的人格管理器、权限模式循环、分支选择器、快照/回滚、上下文分解、技能与设置弹窗、配置编辑器、深色模式，以及默认收起、鼠标贴近左缘即滑出的会话抽屉。

**TUI**（`internal/tui`）：bubbletea 前端，同一引擎：命令面板（Ctrl+K）、斜杠命令、APPA 模式循环（shift-tab）、TODO.md 清单渲染、会话恢复。

**技能**：42 个预置技能（语言专家、框架专家、以及 rigorous-coding、agent-orchestration、spec-driven-development 等领域剧本），加载进系统提示并按关键词触发路由。`list_skills` 向模型暴露它们。

**Matrix 桥接**（`internal/matrix` + `a1 matrix`）：用聊天软件驱动 harness：一个 Matrix 房间桥接到一个 a1 会话，走 GUI 同款的回环聊天 API + SSE（代理侧无新增网络面）。房间消息即提示，回复以分块 markdown 返回并带输入中指示；权限审批用 y/n 决定（超时未答即拒绝）；`!stop`/`!new` 控制会话；重启后延续对话。仅支持明文房间；房间即信任边界。详见 [doc/matrix.md](doc/matrix.md)。

**stoat 桥接**（`internal/stoat` + `a1 stoat`）：同一座桥，第二种协议：一个 stoat.chat 频道桥接到一个 a1 会话，仍走 GUI 同款的回环聊天 API + SSE（代理侧依旧无新增网络面）。回复按平台 2,000 字符上限分块，回合运行期间显示输入中指示，审批用 y/n 决定（超时未答即拒绝），`!stop`/`!new` 控制会话，重启后延续。其他机器人不参与对话；频道即信任边界。WebSocket 部分为手写的 RFC 6455 客户端（`internal/ws`），零新增依赖。详见 [doc/stoat.md](doc/stoat.md)。

**Discord 桥接**（`internal/discord` + `a1 discord`）：第三种界面，按路线图锁定的裁决实现：机器人令牌、网关 v10 跑在同一套手写 WebSocket 上、`!` 前缀命令、回复按 2,000 个 UTF-16 单元分块、发送路径带桶感知限速 pacing（发前等待、429 后睡眠重试、全局锁定）。需在开发者门户开启 MESSAGE CONTENT 意图。详见 [doc/discord.md](doc/discord.md)。

**扩展与 MCP**：PXB 子进程扩展（`~/.a1/extensions` 下的 `a1.yaml`）、MCP 元工具（`mcp_list` / `mcp_inspect` / `mcp_call`，永不把原始 schema 压给模型）。

---

## 哲学

能力优先，控制次之。大多数框架靠收缩工具面来防止模型做坏事；A1 给模型所有有用的工具，再用权限策略和可观测性管理风险。上下文管理很便宜，能力很贵。有了基于折叠的压缩，一个工具的边际成本接近零，而冷门工具被触发时为整个工具面买单。

---

## 文档

[doc/](doc/): [模型配置](doc/models.md) · [扩展](doc/extensions.md) · [MCP](doc/mcp.md) · [Matrix 桥接](doc/matrix.md) · [stoat 桥接](doc/stoat.md) · [Discord 桥接](doc/discord.md) · [TUI](doc/tui.md) · [项目结构](doc/project-layout.md) · [上下文折叠数学](doc/context-folding-math.md) · [会话上下文构建](doc/session-context-building.md)

## 状态

活跃开发中。[TODO.md](TODO.md) 追踪下一步工作，[CHANGELOG.md](CHANGELOG.md) 追踪发布。历史工作记录（最初的 issue 积压、各任务的进度笔记）归档在 [doc/history-*.md](doc/)。

## 参与贡献

见 [CONTRIBUTING.md](CONTRIBUTING.md)。AGENTS.md 是仓库的工程约束。用 `make fmt` 格式化；测试用 testify。

## 支持

如果 A1 在你的日常开发中赢得一席之地，欢迎打赏下方开发地址。它直接用于本项目通过 Nano GPT 的 AI token 开发：

```
0xDEE7fa8C421BD038D32e4441ea1aDe72fE973706
```