# 4zfence 机制

本文件随实现更新：每个包落地时补它的一节，写输入、判定与原因码。只写当前实现。

## 与其他仓的边界

- 本仓只给判定与原因码。规则表由操作员在外壳 4zrcin 里逐条编写，登记、审计、转人工与通知都在外壳。
- 规则模式的权威是控制面。本仓解析它并判定，与控制面的 `internal/scope` 共用同一套判定：控制面写规则时校验，资产入库前与事后只读核对时判定。
- 两个包都带一张按会话登记的规则表（`Store`），供引擎的每轮围栏扩展与代理接缝使用。当前的引擎 fork 没有装配围栏扩展，这张表在引擎侧没有调用方；控制面只用无会话的判定入口。

## scoperules：项目范围规则表

### 输入

- `Set`：`enabled`、`default_action`、`shadow`、`rules`（`Rule`：`id`、`action`、`method`、`host`、`path_prefix`）与 `command`（`CommandSection`）。
- `Rule` 的一行：`method` 是 `*` 或以 `|` 相连的动词；`host` 是 `*`、精确主机名、`*.example.com`（整棵子域树）或 CIDR 网段；`path_prefix` 是字面路径前缀，`/` 表示全部。
- `CommandRule` 的一行：`{id, action, target, content, desc}`。`target` 用主机列的同一套写法，`content` 是对命令原文的 Go 正则，`*` 是匹配一切的字面值。
- `Parse(raw []byte)` 解析一份清单。动作只有 `record`、`review`、`block` 三个值。

### 判定

- `Parse` 在文档级拒绝：非法 JSON、不可用的 `default_action`、超过 512 行、命令节非法，都返回错误。行级容错：解析不了的 CIDR、不以 `/` 开头的 `path_prefix`、未知动作、没有主机的行被丢弃，`Warnings` 记下每一行，调用方记日志。
- `Judge(method, rawURL)` 自上而下，第一条命中的行赢，未命中落到 `default_action`。`judged` 为 false 表示未启用或请求解析不了，调用方不得编出裁决。未命中时 `DefaultMissed` 为 true。
- `JudgeConnect(rawURL)` 判定一条 CONNECT 隧道：只有主机形态，方法与路径为空的行才能命中。`RequestHost` 读出授权形态（`host:port`）里的主机。
- `HostMatches(pattern, host)` 与 `RequestHost(rawURL)` 对外，供实例红线的域名行沿用同一套主机语义。
- 路径按两种写法比较：收到的转义写法，与规范化后服务器看到的写法。`record` 行要两种写法都落在前缀内才算命中；`review` 与 `block` 行任一种写法落在前缀内就命中。
- `JudgeCommand(raw)` 判定一条命令：内容格与对象格同时成立的行命中，处置最重的行赢（`block` > `review` > `record`，同重按表序）。对象是从命令文本里词法提取的目标（`CommandTargets`）。没有可见目标的命令在对象轴上空真通过。未命中时落到 `command.default_action`，理由里点名没有任何一行放行的目标（`target=` 记号）；目标用变量、范围或清单文件等间接写法指代时，理由里说明对象轴没有看到它。
- `shadow` 为 true 时照常判定并返回裁决，`Verdict.Shadow` 为 true，由调用方只记录不执行。

### 会话表

- `Store` 按会话登记规则集，最多 64 个会话。`SetRules` 在表满时返回 `ErrCapacity`，调用方应拒绝这一轮，而不是在某个会话不知情时丢掉它的围栏。
- `ParkSession` 与 `TakeParkedSession` 在会话轮换时交接规则集；`InheritSessionRules` 让子会话继承父会话的规则集，父会话不存在时返回错误，调用方应拒绝创建子会话。

### 原因码与已知限制

- 本仓不设原因码；裁决带 `action`、命中的 `rule_id` 与一句中文理由。
- `Verdict` 里的 `Passive` 与 `DefaultMissed` 是旧引擎分叉协议用过的线上形态，本仓只保留字段，不产生 `Passive`。
- CIDR 行按目标解析出的地址匹配，解析结果有缓存；不做 IDNA 转换。
- 对象提取只看直接写在命令里的地址：文件、变量、脚本里的目标不可见。内容格、实例红线与判定器是这些情况的兜底。

## globalfence：实例红线

### 输入

- `Set`：三张表各带开关——`enabled_commands` 与 `commands`（`CommandRule`：`id`、`pattern`、`desc`、`action`）、`enabled_domains` 与 `domains`（`DomainRule`：`id`、`host`）、`enabled_allow_domains` 与 `allow_domains`；另有 `builtin_enabled` 与 `builtin_disabled`。
- 命令动作只有 `deny` 与 `review`：`deny` 直接拒绝，`review` 交给审批队列。
- 域名行是裸域名（含整棵子域树）或 CIDR 网段，与范围规则表的主机列同一套语义。
- 关闭的表保留行但不判定。

### 判定

- `Parse(raw []byte)`：每个 `pattern` 必须能编译，动作必须是 `deny` 或 `review`，否则返回 `InvalidSetError`（带行 id 与原因）。`builtin_enabled` 缺省为开。放行表里 `*` 与前缀长度为 0 的网段被丢弃并记入 `Warnings`：放行全部等于关闭项目围栏。
- `JudgeCommand(text)`：文本命中启用的模式即返回该行。未命中、表未启用、集合为空或为 nil 都返回 false。
- `DomainHit(host)`：返回第一条命中的禁连域名行。`AllowDomainHit(host)`：返回第一条命中的放行行。禁连表优先于放行表，也优先于项目规则：项目放行了某个域名，红线仍然拒绝。
- 会话表的用法与范围规则表相同（`SetRules`、`ParkSession`、`InheritSessionRules`）；`BuiltinSwitches` 读出某会话对内置清单的开关。

### 原因码与已知限制

- `InvalidSetError` 的文案是「global fence 规则 <id>：<原因>」；范围规则表的错误以 `scope rules:` 开头。
- 表满返回 `ErrCapacity`，与范围规则表同一处置：拒绝这一轮。

## config：准入判定器的配置节

### 输入

- `Config`：`provider`（`none`、`jev`、`llm`、`hybrid`）、`mode`（`auto` 或 `safe`）、`scope`（只判定这些工具，空表示全部）、`allow_prefixes`（仅 `safe` 模式）、`on_error`（仅 `llm` 与 `hybrid`：`allow`、`review`、`block`）、`timeout`、`concurrency`、`shadow` 与 `llm`（`LLMConfig`：`base_url`、`model`、`api_key`、`temperature`、`max_tokens`）。
- 节键是 `fence`。零值配置合法，表示不装判定器。

### 校验

- `Defaults` 在副本上补默认值：`mode` 为 `auto`，`timeout` 为 `3s`，`concurrency` 为 8，`llm` 与 `hybrid` 的 `on_error` 为 `review`，`llm.max_tokens` 为 128；`scope` 去空白、去空项。
- `Validate` 的默认值先补齐再判，所以 `concurrency` 为 0 读作默认，不拒绝；`scope` 里的空工具名按原文拒绝。每条拒绝的理由都点名字段。
- `LLMTimeout` 返回判定请求的超时。
- 没有选 `llm` 或 `hybrid` 时不得填写 `llm` 节。

### 迁移

- 旧文档把判定器的键放在 `guardrail` 节。`MigrateDocument` 在内存里把这些键（`on_error`、`shadow`、`scope`、`allow_prefixes`、`timeout`、`concurrency`、`llm`，以及取值为 `llm` 或 `hybrid` 的 `provider`）挪到 `fence` 节，返回是否挪动与一条说明。已存在的 `fence` 值优先，旧键只移除，不逐字段合并；`guardrail` 节空了就删掉。
- `MigrateSections` 是同一过程对「按键分节的映射」的版本，原地改写。
- 启动时从不改写操作员的文件；落盘由控制面的保存路径完成。
