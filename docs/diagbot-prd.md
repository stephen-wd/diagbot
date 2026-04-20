# DiagBot 产品需求与系统设计

## 1. 当前产品定位

DiagBot 当前应被定义为：

`GitHub Issue 驱动的自动化 issue 分析与证据搜集服务`

它不是一个”只会 grep 几行日志”的小工具，也不是一个”全自动根因分析机器人”，**也不是研发的排查工作区**。

它的主价值是：

1. 研发、QA、产品在 GitHub 业务仓库里提 issue。
2. 系统根据 `repo -> project`、AI 解析结果和配置，自动判断是否进入诊断流程。
3. 一旦进入诊断流程，优先执行 `证据快照`，尽快把可能后续会 rotate 掉的日志保存下来。
4. 原始日志和分析结果由 DiagBot 保管，并以**结构化输出**（系统页、下载链接、GitHub 摘要评论）暴露给研发。
5. 研发在自己的工作流（IDE / 终端 / GitHub）里完成真正的排查，DiagBot 的输出只是其中一份输入材料。

因此，当前主线不是”精准检索几条日志”，也不是”研发在 DiagBot 内完成诊断”，而是：

`自动分析 issue → 先保全证据 → 做初步分析 → 把结果交给研发使用`

## 2. 核心设计原则

1. `DiagBot 是服务，不是工作区`
   DiagBot 自动做 issue 分析和证据搜集，输出供研发消费；研发不在 DiagBot 里完成排查。系统页是结果查看页，不是诊断工作台。

2. `GitHub 是入口和通知层`
   issue 在 GitHub 提，摘要回写到 GitHub，研发通过 GitHub 或系统页跳入详情，但真正的排查动作发生在研发自己的环境里。

3. `证据保全优先于精准命中`
   先抓取足够完整的时间窗口日志快照，再做规则筛选和 AI 摘要。

4. `AI 负责理解与总结，不负责决定权限边界`
   AI 可以解析 issue、补足上下文、总结证据，但不能自由决定抓哪些机器、跑哪些命令。

5. `一个 issue 对应多份 evidence`
   多次采集、多台机器、多种日志路径、多种时间窗口，都应被建模为同一 issue 下的多份证据。

6. `系统必须可追溯`
   采集了什么、什么时候采集、来自哪台机器、对应哪个 issue，都必须能查到。

7. `GitHub 上默认只放摘要和系统链接`
   原始日志不应直接贴到 GitHub 评论里。

8. `审批不阻塞首轮保全`
   对高风险环境，系统应先做受限快照保全；审批控制的是原始 artifact 查看、下载、扩采和更高风险动作。

## 3. 目标用户与产品目标

### 3.1 目标用户与核心任务 (JTBD)

DiagBot 是机构内部工具，不对外。**DiagBot 不是研发的排查工作区**，而是一个自动工作的服务。研发不"登录 DiagBot 做诊断"，研发消费 DiagBot 自动产出的证据和分析结果。

角色划分：

1. `issue 来源`：研发、QA、产品都可能在业务仓库提 issue。QA 和产品多在验收测试中提。
2. `DiagBot 输出的消费者`：研发。研发在自己的工作流（IDE / 终端 / GitHub / 数据库 / 监控）里排查问题，DiagBot 的证据与摘要是其中一份输入。
3. `非用户`：QA 和产品不登录 DiagBot 系统页，只在 GitHub 上看到汇总评论知道进度即可。

研发作为消费者的核心任务（JTBD）：

1. 不需要 SSH 到每台机器，也不需要担心日志已经 rotate，就能在 DiagBot 里找到涉事时间窗口的完整日志。
2. 拿到一份快速可读的分析摘要，判断是否需要深入；不需要 DiagBot 给出根因。
3. 需要深入时，直接下载原始 artifact 带到自己的分析工具里继续。

研发作为消费者的成功标准：

1. 打开 DiagBot issue 页（或 GitHub 汇总评论里的链接），能立刻看到 issue 的分析结果、证据列表、原始 artifact 下载。
2. 研发不必反向"喂数据给 DiagBot"、不必在 DiagBot 内维护调查状态；DiagBot 的状态只反映自身的采集/分析进度。

### 3.1.1 用户定位对产品设计的影响

1. `系统页是结果查看页`，不是诊断工作台。页面按研发阅读习惯设计，信息密度与术语不做简化。
2. `不要在系统页堆排查辅助功能`。比如不做"排查笔记"、"任务清单"、"多人协作讨论"等功能——那些属于研发自己的工作流，不是 DiagBot 的职责。
3. `issue 来源多样是一等事实`。QA / 产品提的 issue 文案经常是用户视角（"点击按钮报错"），AI 解析必须能从这类非技术文本中抽出 `environment`、业务 ID 与时间。
4. `staging / 测试环境是一等场景`。QA 和产品的验收都在测试环境发生，默认路由、默认时间窗、默认审批策略都要把 `test / staging` 作为主场景之一，不要只围绕 prod 设计。
5. `GitHub 汇总评论会被 issue 作者看到`（可能是 QA / 产品）。评论里应该有状态、证据数量、系统链接，让作者知道进展；但评论文案不需要刻意通俗化——这是次级约束。
6. `AI 摘要是研发的快速阅读入口`，不是最终结论。它帮研发决定"要不要深入"，不需要替研发下判断。因此 AI 摘要不是 MVP 必需项，模板摘要足以支撑闭环。

### 3.2 业务目标与度量基线

DiagBot 作为服务的目标是"让研发更快拿到可用证据和分析结果"，而不是"让研发在 DiagBot 里更快完成诊断"。第一阶段上线前应先在 1–2 个试点仓库记录以下基线值，否则上线后无法判断产品是否带来提升。

1. `缩短从 issue 提交到拿到首批证据的时间`
   - 基线：上线前人工排查从 issue 打开到拿到日志平均耗时 (P50 / P90)
   - 目标：P50 ≤ 5 分钟、P90 ≤ 15 分钟

2. `降低手工登录服务器、找日志、下载留档的成本`
   - 基线：一次排查平均 SSH 到几台机器、手工下载几个日志文件
   - 目标：研发在 MVP 阶段 80% 的诊断类 issue 不需要手动 SSH

3. `防止日志轮转导致证据丢失`
   - 基线：过去 3 个月内"想查日志时已被 rotate"事件的数量
   - 目标：上线后该事件归零

4. `形成 GitHub 与 DiagBot 的稳定双向关联`
   - 基线：/
   - 目标：每个诊断类 issue 都能在 GitHub 汇总评论里跳回系统页，且系统页能反跳回 GitHub

明确**不是** DiagBot 的目标：

1. 缩短研发的根因定位时间（研发的排查过程不在 DiagBot 内完成，DiagBot 管不到）
2. 替代研发的分析与判断
3. 在系统页内提供完整的排查工作台

### 3.3 用户目标

1. issue 提交人可以写自由文本，不需要严格按模板填写（包含 QA / 产品的用户视角描述）。
2. 研发不需要知道具体日志在哪台机器、哪个目录。
3. 如果上下文不足，机器人只追问真正必要的信息，例如 `environment`。
4. 研发打开系统页面时，可以直接看到这个 issue 的分析结果、已保存的日志快照和原始 artifact 下载入口。

### 3.4 非目标

第一阶段不做：

1. 自动修复线上问题。
2. 让 AI 直接生成并执行任意 shell 命令。
3. 只靠 AI 直接断言根因。
4. 把完整原始日志直接贴到 GitHub 评论里。

## 4. 典型使用场景

### 场景 A：运行故障排查

用户在业务仓库里提 issue：

`任务进度显示 100%，但状态是失败，请帮忙排查`

系统处理路径：

1. 根据 `repo` 识别默认 `project`。
2. AI 结合 issue 正文、评论、图片解析出 issue 更可能是 `runtime_diagnostic`。
3. 如果缺环境，机器人先追问；如果环境已明确，则直接进入日志快照。
4. 系统从对应环境的服务器上抓取宽时间窗口日志，保存为多份 evidence。
5. GitHub 评论更新为：
   - 当前状态
   - 已保全的证据数量
   - DiagBot 系统链接

### 场景 B：非诊断类 issue

用户提的是：

`新需求：增加导出功能`

系统处理路径：

1. AI 判定为 `change_request` 或 `product_issue`。
2. 不进入日志采集。
3. 不要求用户补环境、trace_id 等诊断字段。

### 场景 C：日志分散在服务器文件中

系统尚未接入 Loki 或 Elastic，日志只存在多台服务器文件里。

系统处理路径：

1. 根据 `project + environment` 找到主机列表和日志路径。
2. 通过受控的 `ssh_file` 方式并发抓取日志文件。
3. 优先抓取时间窗口快照和相关 rotated 文件。
4. 保存到系统工件目录或对象存储。

### 场景 D：QA / 产品在验收测试中提 issue，DiagBot 自动搜集证据

QA 在 `staging` 执行验收用例，某个操作返回报错或行为与预期不符。QA 在对应业务仓库里提 issue：

`在订单详情页点击"导出"按钮，页面提示"导出失败，请稍后重试"。预期应生成 Excel 文件。操作时间 15:40 前后，订单号 #A12039。` （附截图）

系统处理路径：

1. AI 结合 issue 正文、截图、订单号判断为 `runtime_diagnostic`，环境识别为 `staging`。注意 issue 文案是用户视角而非日志视角，解析层必须能从这类非技术文本中抽取关键字段。
2. Planner 按 `staging` 默认窗口（±30 分钟）从对应服务抓取快照。
3. 规则层扫描 `订单号 #A12039` 或相关 trace 片段，生成命中片段。
4. evidence 和 artifact 落盘，供研发取用。
5. GitHub 汇总评论回写状态 + 证据数量 + 系统链接，让 QA 知道进度并让研发一键跳入结果页。
6. 研发顺着 GitHub 评论或 DiagBot 系统页看到分析结果和命中片段，必要时下载原始 artifact 带到自己熟悉的工具里继续排查。

这个场景是 DiagBot 的高频场景之一，其价值在于：QA 提 issue 后不用再 at 研发说"你看一下"；研发接手时现场日志已经在那等着，不用再回头翻机器。

## 5. 产品主流程

当前推荐的主流程应明确为：

```text
GitHub Issue / Comment
        |
        v
GitHub App Webhook
        |
        v
Issue Ingestion
        |
        v
AI + Rule Parsing
        |
        +--> 非诊断类: skip
        |
        +--> 缺关键信息: GitHub 追问
        |
        v
Evidence Snapshot Planner
        |
        v
Log Collection
        |
        v
Artifact Store + Evidence Index
        |
        v
Rule Analysis + AI Summary
        |
        +--> DiagBot Issue Detail Page
        |
        v
GitHub Summary Comment + System Link
```

这个流程里有两个关键判断：

1. `是否需要诊断`
   由 AI 分类和规则校验共同决定。

2. `是否可以开始采集`
   由配置、权限和环境识别结果共同决定；审批默认不拦截首轮低风险快照。

## 6. 核心产品概念

### 6.1 Issue 结果页

DiagBot 系统中每个 GitHub issue 都应对应一个结果页：

`/issues/{org}/{repo}/{number}`

它是 DiagBot 自动分析与采集结果的查看入口，**不是排查工作台**。它只呈现 DiagBot 产出的东西：

1. GitHub issue 基本信息
2. DiagBot 对该 issue 的分析状态（分类、环境、已抽取的字段）
3. 已采集 evidence 列表
4. 每份 evidence 的摘要、采集时间、时间窗口、来源主机
5. 原始 artifact 下载地址
6. 规则分析结果和 AI 摘要

不在结果页范围内的功能（属于研发自己的工作流，不该搬进 DiagBot）：

1. 排查笔记 / 多人讨论 / 任务清单
2. 调查状态 / 根因标注 / 跟进项
3. 与代码仓库的深度集成（跳转行号、关联 PR）

信息密度和术语按研发阅读习惯保留，不为非技术读者简化。结果页上的"操作入口"（rerun、扩窗口、审批等）是对 DiagBot 采集行为的控制，而不是研发的排查操作。

### 6.2 Evidence

`evidence` 是 DiagBot 的核心数据对象。

一个 issue 应支持多份 evidence，常见维度包括：

1. 不同主机
2. 不同日志路径
3. 不同时间窗口
4. 不同 rerun
5. 不同采集模式，例如 `snapshot`、`filtered`

`issue -> many evidence`

而不是：

`issue -> one merged log file`

### 6.3 Artifact

`artifact` 是原始日志或脱敏日志的实际文件载体。

每条 evidence 可以带一个 artifact，也可以在后续生成多个派生 artifact，例如：

1. 原始快照
2. 脱敏快照
3. 精选片段

### 6.4 GitHub Summary

GitHub 上只维护一个机器人汇总评论，持续更新而不是频繁新增评论。

汇总评论应包含：

1. 诊断状态
2. 已识别上下文
3. 已采集 evidence 数量
4. 最新摘要
5. DiagBot 系统链接

## 7. 模块设计

### 7.1 GitHub 接入层

职责：

1. 接收 `issues` 和 `issue_comment` webhook
2. 校验签名
3. 做 delivery 去重
4. 保留事件留痕

建议：

1. 使用组织级 GitHub App
2. 每个业务仓库保留自己的 issue
3. 后端统一按 `org/repo/issue_number` 建立上下文

### 7.2 AI 解析层

职责：

1. 判断 issue 类型：
   - `runtime_diagnostic`
   - `product_issue`
   - `change_request`
2. 从 issue 正文、评论、图片中提取：
   - environment
   - time_range
   - identifier
   - symptom
3. 标注缺失项和置信度

原则：

1. `repo` 已知时，优先由系统提供默认 `project` 上下文
2. 评论中的后续补充应覆盖前文
3. 明确环境词应有规则兜底
4. 缺环境时追问，而不是盲查

### 7.3 路由与配置中心

配置中心至少要维护：

1. `org/repo -> default project`
2. `project + env -> log source`
3. `project + env -> hosts`
4. `project + env -> log_paths`
5. `project + env -> approval policy`
6. `project + env -> default snapshot window`

当前优先适配的日志源应是：

1. `ssh_file`
2. 之后再扩展到 `loki`、`elastic/opensearch`

### 7.4 Evidence Snapshot Planner

这层决定：

1. 抓哪些主机
2. 抓哪些路径
3. 抓多大的时间窗口
4. 是否需要同时抓 rotated 文件

它不应该只围绕”关键词是否命中”来决定是否抓日志。

更合理的策略是：

1. 先按 `project + env + issue_created_at` 给出一个默认快照窗口
2. 如果 issue 里有明确 `trace_id/taskId/bookId/error_code`，把它们作为后续摘要和二次筛选依据
3. 首次采集优先保全证据，而不是过早过滤
4. `prod` 默认也应允许受限快照，避免审批导致证据窗口错过

`受限快照` 不是一个原则，而是一组具体的默认值。建议配置中心按环境给出下列参数，超过即需要审批扩采：

| 参数 | `dev / staging` 默认 | `prod` 默认 |
| --- | --- | --- |
| `time_window` | ±30 分钟 | ±15 分钟 |
| `max_hosts` | 5 | 3 |
| `max_paths_per_host` | 3 | 2 |
| `max_bytes_per_artifact` | 200 MB | 100 MB |
| `allow_rotated` | true | 仅最近 1 个 rotated |
| `path_whitelist` | 项目配置 | 项目配置，强制生效 |

超出上限的采集请求，必须走 §10 的审批流程，而不是由 Planner 自行放开。

### 7.5 日志采集层

#### `ssh_file`

当前主路径。

要求：

1. 只读 SSH 用户
2. 白名单目录
3. 支持多机并发
4. 支持非默认 SSH 端口
5. 支持后续扩展为抓取 rotated 文件

#### `loki` 或其他中心化日志

后续路径。

角色应是：

1. 作为更高效的检索和摘要入口
2. 但不改变“先保全证据，再分析”的产品主线

### 7.6 工件管理层

职责：

1. 保存原始日志快照
2. 为 evidence 建立 artifact 索引
3. 提供系统内下载能力
4. 后续支持脱敏版本和对象存储
5. 执行保留与清理策略，防止磁盘被无限占用

当前实现可以先用本地 `ARTIFACT_DIR`，但长期建议抽象为：

1. 本地文件系统
2. S3 / MinIO / NAS

`snapshot-first` 的代价是 artifact 体积会迅速膨胀，存储策略必须在 MVP 就给出粗糙但明确的答案（详见 §15）。

### 7.7 分析层

建议分两层：

#### 第一层：规则分析

输出：

1. 是否命中错误关键字
2. 样本中最可疑的模式
3. 下一步建议

#### 第二层：AI 总结

输出：

1. 面向人的摘要
2. 缺失信息追问文案
3. 证据之间的归纳

AI 不应直接负责：

1. 决定抓哪些机器
2. 决定执行什么 shell 命令
3. 绕过审批和权限策略

### 7.8 GitHub 回写层

GitHub 回写是 DiagBot 把自动产出告知外部的主要触点，职责是：

1. 状态通知
2. 摘要同步
3. 系统链接回填
4. 在需要审批时，提示”证据已保全，查看或扩采需授权”

汇总评论的受众主要是研发，但 issue 作者（可能是 QA / 产品）也会看到。因此：

1. 评论应包含当前状态、已采集 evidence 数量、系统页链接，让 issue 作者能看到进度
2. 文案以简洁清晰为准，不需要刻意通俗化或避开术语
3. 原始日志片段不直接贴到评论，深入信息都在系统页

推荐模板：

```md
## DiagBot 状态更新

- status: collecting
- project: order-service
- environment: prod
- evidence: 3 artifacts collected
- latest summary: found repeated timeout errors around 10:23
- system: https://diagbot.example.com/issues/acme/order-service/321
```

## 8. 数据模型建议

### 8.1 issue_context

记录 GitHub issue 与系统状态的映射。

### 8.2 diag_run

记录一次采集与分析尝试。

### 8.3 evidence

每条 evidence 代表一次具体的证据采集结果。

建议字段：

1. `issue_ref`
2. `run_id`
3. `source_type`
4. `source_ref`
5. `host`
6. `log_path`
7. `capture_mode`
8. `start_at`
9. `end_at`
10. `artifact_path`
11. `artifact_size`
12. `status`
13. `captured_at`

### 8.4 analysis_result

记录规则分析和 AI 总结结果。

### 8.5 webhook_event

记录 GitHub delivery 和解析结果，用于排障和审计。

## 9. 核心流程设计

### 9.1 Issue Opened

1. GitHub App 收到 `issues.opened`
2. 写入 webhook event
3. 解析 issue
4. 如果是非诊断类 issue，直接跳过
5. 如果缺关键字段，回 GitHub 追问
6. 如果可以诊断，创建 run
7. 执行 evidence snapshot
8. 保存 evidence 和 artifact
9. 生成摘要
10. 更新 GitHub 汇总评论和系统链接

### 9.2 Issue Comment Created

1. 收到 `issue_comment.created`
2. 重新拉取 issue 最新上下文
3. 评论中的补充信息可以推进 issue
4. 如果补齐环境等关键字段，则进入采集
5. 生成新 run，但保留历史 evidence

### 9.3 Rerun / Resnapshot

当需要扩大时间窗口、补抓其他机器或重新分析时：

1. 创建新的 run
2. 保留旧 evidence
3. 新 evidence 追加到 issue 结果页

Rerun 是对 DiagBot 采集行为的控制，而不是研发的排查操作。触发者可以是研发，也可以是运维或自动规则；但"为什么触发 rerun"的决策在研发自己的工作流里完成，DiagBot 只负责执行。

## 10. 安全与权限

1. `prod` 默认允许受限快照（定义见 §7.4 表格），但原始 artifact 查看、下载和扩采需要审批或授权
2. 原始日志默认不直接回 GitHub
3. 所有 artifact 后续都应支持脱敏版本
4. 系统应记录：
   - 谁触发了采集
   - 采集了哪些主机和路径
   - 何时下载了 artifact
5. `管理后台认证` 不是工程化收尾动作，而是 `prod` 接入前的硬门槛。任何在 prod 环境持久化日志的部署，上线前必须完成基础认证（详见执行计划阶段 4）。
6. 审批范围清晰化：以下动作必须走审批，不得由 Planner 自行放开：
   - 时间窗口或主机数超过 §7.4 默认值
   - 查看或下载原始（未脱敏）artifact
   - 采集 `path_whitelist` 之外的路径
   - 任何跨项目或跨环境的批量采集

## 11. MVP 范围

第一阶段 MVP 应只回答四个问题：

1. 这个 issue 是否属于运行故障诊断
2. 如果需要诊断，它属于哪个项目和环境
3. 是否已经把关键日志快照保全到系统中
4. 系统页里是否能看到 evidence 列表和原始 artifact

### 11.1 MVP 中 AI 的最小职责

AI 稳定性是 §13 列出的首要风险。MVP 阶段 AI 的职责要收窄到卡流程的两件事，其他能力先用规则或模板兜底，待分类与抽取稳定后再增强。研发作为 DiagBot 输出的消费者，可以直接读原始日志和命中片段在自己的工具里继续分析，因此 AI 摘要不是 MVP 必需项：

| AI 能力 | MVP 是否必需 | 兜底方案 |
| --- | --- | --- |
| issue 类型分类（`runtime_diagnostic` 等） | 必需 | 规则关键字 + 人工标注 label |
| 关键字段抽取（`environment`、`trace_id` 等） | 必需 | 规则 + issue 模板引导；需兼容 QA / 产品视角的非技术文案 |
| 证据摘要 / AI 总结 | 不必需 | 先用"命中行 + 前后 N 行"模板 |
| 缺失信息追问文案 | 不必需 | 先用固定模板追问 |
| 业务 ID / 错误码归纳 | 不必需 | 后续阶段再做 |

### 11.2 MVP 不要求

1. 一开始就精准根因判断
2. 一开始就支持所有日志源
3. 一开始就支持复杂权限矩阵
4. 一开始就有 AI 自动摘要；模板化摘要足以支撑 MVP 闭环

## 12. 当前最优落地顺序

产品层的推进顺序概要如下；具体任务拆分与进度以 `docs/execution-plan.md` 为准。

1. `真实仓库试点联调 + MVP 基线度量`（不先堆能力，先在真实 issue 流下验证闭环）
2. `AI 解析 + repo/project/env 路由`（兼容 QA / 产品视角的非技术文案）
3. `snapshot-first` 的 `ssh_file` 证据采集（含 §7.4 的受限快照默认值）
4. `artifact 保留策略 + 采集降级路径`（§15 / §16 不可延后）
5. `issue -> many evidence -> artifact` 数据链路 + Issue 结果页增强
6. `GitHub 汇总评论 + system link`
7. `管理后台认证 + 脱敏 + 审批 + 审计`（prod 上线前置）
8. `AI 摘要层增强 + 历史案例 / runbook 检索`
9. `Loki / Elastic 等更多日志源`

## 13. 关键风险

1. AI 解析不稳定，导致环境或 issue 类型判断错误
2. 只做精准检索而不做证据快照，会在日志轮转后失去排查价值
3. 多台机器和 rotated 文件会让采集量迅速放大
4. 如果没有脱敏和权限控制，原始日志暴露风险很高
5. 如果 GitHub 评论塞入原始日志，关键信息反而被淹没（应坚持"评论只放摘要 + 链接"）
6. `snapshot-first` 的隐性成本炸弹：artifact 目录若无保留策略与大小上限，第一个真实试点就可能爆盘（缓解见 §15）
7. 采集依赖（SSH、AI、GitHub API）任一不可用都会阻塞主流程，缺降级路径会放大故障影响面（缓解见 §16）
8. 入口与 GitHub 强耦合：如果未来需要接 Jira / Linear / 飞书工单等入口，当前架构需要先完成"入口适配层"的抽象
9. 产品边界漂移：一旦在系统页加入"排查笔记 / 讨论 / 任务"等工作区类功能，DiagBot 就偏离"自动化分析与证据服务"的定位，维护成本与歧义会快速上升

## 14. 当前决策结论

当前版本应明确坚持以下决策：

1. `DiagBot 是自动化 issue 分析与证据搜集服务，不是研发的排查工作区`
2. `GitHub 是入口和通知层`；issue 进来、摘要出去，真正的排查发生在研发自己的工作流里
3. `DiagBot 系统页是结果查看页，不是诊断工作台`；不在系统页里做笔记、讨论、任务跟踪等排查辅助功能
4. `snapshot-first` 优先于 `query-first`
5. `一个 issue 可以对应多份 evidence 和多个 artifact`
6. `AI 负责解析和总结，规则与配置负责边界控制`
7. `issue 来源是研发 / QA / 产品，系统直接用户只有研发`；QA / 产品不登录系统
8. `受限快照` 是一组具体默认值，不是一个口号
9. `管理后台认证`、`存储保留策略` 与 `采集降级路径` 是 prod 上线的前置条件，不是后置事项

这套定义把 DiagBot 的边界收紧为”自动分析 + 自动搜集 + 暴露结果”，避免它漂移成”研发排查工作台”——后者既不是当前需求，也会和研发已有的工作流重复。

## 15. 存储与保留策略

`snapshot-first` 必然带来 artifact 体积膨胀，MVP 就必须给出一份粗糙但明确的存储策略，而不是 punt 到”后续”。

### 15.1 保留策略默认值

| 条件 | 默认保留 |
| --- | --- |
| issue 处于 `open` 或 `collecting` | 不清理 |
| issue 处于 `closed` 且无审批下载 | 30 天后清理 |
| issue 处于 `closed` 且至少被下载过一次 | 90 天后清理 |
| `prod` 环境的 artifact | 最短保留 30 天，受合规/审计策略覆盖时延长 |

### 15.2 大小与并发上限

1. 单份 artifact 硬上限：见 §7.4 `max_bytes_per_artifact`
2. 单 issue 累计 artifact 硬上限：默认 1 GB，超过需审批继续采集
3. 系统级磁盘水位：`ARTIFACT_DIR` 使用率超过 80% 时，触发告警并拒绝新增非 `prod` 采集；超过 90% 时拒绝所有新增采集

### 15.3 去重与截断

1. 同一个 `project + env + host + log_path + time_window` 的重复采集应复用已有 artifact，不重复落盘
2. 超过单份上限时截断而不是拒绝，并在 evidence 元数据里显式标记 `truncated=true` 以及被截断的时间区间
3. 后续接入对象存储后，保留策略由 bucket lifecycle 负责执行，不由应用层重复实现

## 16. 失败与降级策略

生产环境里，每一个外部依赖都会以意想不到的方式失败。MVP 必须先定好”失败时系统还能提供什么价值”。

### 16.1 采集依赖失败

| 依赖 | 失败模式 | 降级策略 |
| --- | --- | --- |
| SSH 主机不可达 | 超时、端口拒绝、密钥拒绝 | 标记该主机 evidence 为 `failed`，继续采集其他主机；issue 状态可进入 `partial_collected` |
| SSH 权限不足 | 路径不可读 | 记录失败路径到 evidence 元数据，跳过该路径，其他路径继续 |
| 单台主机采集超时 | 日志过大或 I/O 慢 | 截断并标记 `truncated=true`，不阻塞其他主机 |

### 16.2 AI 依赖失败

| 失败模式 | 降级策略 |
| --- | --- |
| AI API 超时或不可用 | 自动回退到纯规则解析；issue 仍然可以被分类和采集 |
| AI 返回结果置信度低 | 走”缺关键信息”分支，回 GitHub 追问，而不是盲目采集 |
| AI 图片抓取失败 | 降级为纯文本分析，在 prompt 里显式注明”图片不可用” |

### 16.3 GitHub 回写失败

| 失败模式 | 降级策略 |
| --- | --- |
| GitHub API 限流或 5xx | 异步重试队列，不阻塞 evidence 采集；系统页仍保持权威状态 |
| 评论回写失败 | 在系统页上标记”GitHub 同步失败”并暴露重试入口 |
| webhook delivery 丢失 | 定期按 `org/repo` 做对账扫描，补抓缺失的 issue |

### 16.4 系统页失败

如果系统页不可用，GitHub 摘要评论里的系统链接应退化为文本提示（例如”系统页暂不可用，请联系平台”），而不是断链。采集本身应与 UI 解耦，即使前端挂掉也能继续完成证据保全。
