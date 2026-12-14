# 4zfence

4zrcin 的围栏：一个 Go module，回答「这次请求或这条命令在不在范围内、越界了怎么处置」。

三个纯库，只依赖标准库：

- `scoperules`：项目的范围规则表——按方法、主机与路径前缀判定请求，按命令里直接写出的目标与内容判定命令；每条行的处置是记录、转人工或拦截
- `globalfence`：实例红线——全局禁用的命令模式与禁连域名，优先于项目规则
- `config`：围栏准入判定器的配置节，以及从旧 `guardrail` 节迁移键的过程

本模块从 4zrcin 旧引擎分叉（c1ayooo/cyber-harness 的 `exts/4zfence`）中取出。`judge.go`（代理接缝的别名）和依赖旧分支 `aop/payloads` 的部分没有带过来。

机制见 [docs/4zfence.md](docs/4zfence.md)，协作约定见 [AGENTS.md](AGENTS.md)。

许可：AGPL-3.0，与 4zrcin 相同；来源声明见 [NOTICE](NOTICE)。
