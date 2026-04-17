# DiagBot 需求分析与系统设计

## 1. 背景

目标是建设一个基于 GitHub Issue 驱动的自动诊断系统：

1. 用户提交 Issue。
2. 系统识别项目、环境、时间范围、关键标识。
3. 系统判断是否需要采集日志。
4. 系统从对应环境和对应服务器获取日志，或从集中日志平台检索日志。
5. 系统执行初步分析，输出事实、怀疑点和下一步建议。
6. 系统将结果回写到 GitHub Issue，或把脱敏后的日志归档并把访问地址回写到 GitHub。

这不是一个单纯的日志抓取工具，而是一个诊断编排系统。

## 2. 核心问题定义

当前需求里真正复杂的部分不是“如何调用 LLM”，而是下面四件事：

1. 如何稳定识别 Issue 对应的项目、环境、服务和时间范围。
2. 如何稳定定位日志来源，尤其是一个环境多台服务器、多种日志路径、多种部署方式并存时。
3. 如何避免把敏感日志直接暴露到 GitHub。
4. 如何让自动分析有可解释性，而不是只给出不可靠的自然语言结论。

因此系统设计必须遵循：

1. 先做结构化入口。
2. 先做可追溯的证据链。
3. 先做规则化分析，再叠加 LLM。
4. 生产环境默认最小权限和脱敏。

## 3. 产品目标

### 3.1 业务目标

1. 缩短从 Issue 提交到拿到初步证据的时间。
2. 降低人工登录服务器、手工 grep 日志的成本。
3. 在 GitHub 上留下可追溯的分析记录。
4. 逐步沉淀“问题模式 -> 证据 -> 建议”的知识库。

### 3.2 用户目标

1. 提 Issue 时尽量少填自由文本，多填结构化字段。
2. 在几分钟内收到机器人回写的初步分析。
3. 不必自己知道日志在哪台机器上。
4. 对于证据不足的情况，机器人能够明确说明缺什么。

### 3.3 非目标

第一阶段不建议做：

1. 全自动修复线上问题。
2. 自动 SSH 到所有机器后做大范围全文扫描。
3. 把完整原始日志直接贴进 GitHub 评论。
4. 仅依赖 LLM 做根因判断。

## 4. 典型场景

### 场景 A：请求失败

用户提交 Issue，填写：

- project=`order-service`
- env=`prod`
- time_range=`2026-04-17 10:20 ~ 10:35 UTC+7`
- trace_id=`abc123`
- symptom=`下单接口返回 500`

系统根据 `project + env` 找到日志源，按 `trace_id` 检索日志，定位异常栈、相关上下游调用、同时间窗口错误率，然后回写：

1. 已找到 3 条相关 error。
2. 主要异常为数据库连接超时。
3. 影响时间窗口内错误量为 N。
4. 建议检查数据库连接池和网络波动。

### 场景 B：证据不足

用户只写“test 环境有问题”。

系统无法精确定位时，不做模糊大范围扫描，而是自动评论要求补充：

1. 项目名
2. 时间范围
3. requestId / traceId / userId / URL 至少一个

### 场景 C：无集中日志

系统先根据配置识别到该项目还未接入中心化日志，走只读 SSH/Bastion 方案，在限定路径和限定时间窗口内抓取片段，存入对象存储，回写下载地址和摘要。

## 5. 系统边界

## 5.1 输入

1. GitHub Issue opened / edited 事件
2. GitHub issue_comment 事件
3. 人工触发命令，例如 `/diag rerun`、`/diag collect-logs`

## 5.2 输出

1. GitHub 标签更新
2. GitHub 评论更新
3. 日志工件归档
4. 分析结果记录入库
5. 审计日志

## 5.3 外部依赖

1. GitHub App
2. 日志源
3. 对象存储
4. LLM 服务
5. 配置中心或服务目录
6. 可选：集中日志平台，例如 Loki / Elastic / Datadog

## 6. 推荐总体架构

```text
GitHub App
   |
   v
Webhook Handler
   |
   v
Event Queue
   |
   v
Issue Orchestrator
   |----------------------> GitHub Writer
   |                           |
   |                           v
   |                       Issue Comment / Labels
   |
   |--> Project Resolver
   |--> Environment Resolver
   |--> Log Source Router
   |--> Artifact Manager
   |--> Analysis Engine
   |--> Policy / Redaction Engine
   |
   v
State DB / Audit DB
   |
   v
Object Storage

Log Source Router
   |--> Centralized Logs (Loki / Elastic / Datadog)
   |--> SSH / Bastion Collector
   |--> API-based collector
```

## 7. 关键模块设计

### 7.1 GitHub 接入层

职责：

1. 接收 `issues`、`issue_comment` webhook。
2. 校验 webhook secret。
3. 做幂等去重。
4. 将事件投递到队列，避免同步阻塞。

设计建议：

1. 使用 `GitHub App`，不要优先依赖 GitHub Actions。
2. 权限只开 `Issues: Read/Write`、必要时 `Metadata: Read`。
3. 每个 Issue 只维护一个机器人汇总评论，后续通过更新该评论来避免通知轰炸。

### 7.2 Issue 解析器

职责：

1. 解析 Issue Form 字段。
2. 如果用户直接编辑 markdown，也要支持兜底提取。
3. 输出统一的结构化上下文。

输出结构建议：

```json
{
  "repo": "org/repo",
  "issue_number": 123,
  "project": "order-service",
  "service": "api",
  "environment": "prod",
  "time_range": {
    "start": "2026-04-17T10:20:00+07:00",
    "end": "2026-04-17T10:35:00+07:00"
  },
  "identifiers": {
    "trace_id": "abc123",
    "request_id": null,
    "user_id": null
  },
  "symptom": "下单接口返回 500",
  "attachments": []
}
```

### 7.3 路由与配置中心

这是整套系统的核心。

至少要维护下列映射：

1. `project -> service list`
2. `project + env -> log source type`
3. `project + env -> cluster / host group / namespace`
4. `project + env -> log path/query template`
5. `project + env -> retention policy`
6. `project + env -> sensitivity policy`

推荐配置模型：

```yaml
projects:
  order-service:
    owners:
      - team-order
    environments:
      dev:
        source: loki
        query:
          selector: '{service_name="order-service",deployment_environment_name="dev"}'
      test:
        source: ssh
        hosts:
          - test-app-01
          - test-app-02
        files:
          - /data/logs/order-service/app.log
      prod:
        source: loki
        query:
          selector: '{service_name="order-service",deployment_environment_name="prod"}'
        approval_required: true
```

### 7.4 日志采集层

分成两类路径：

#### 路径 A：集中日志平台

优先级最高。

适用场景：

1. 已接入 Loki / Elastic / Datadog / Splunk。
2. 日志有稳定标签，例如 `service`, `env`, `host`, `cluster`。
3. 能按时间范围和标识检索。

优点：

1. 不需要登录多台机器。
2. 查询速度和可维护性更好。
3. 审计和权限更容易统一控制。

#### 路径 B：文件级日志抓取

适合作为过渡方案和兜底方案。

建议做法：

1. 通过 Bastion 或受控 Agent 只读访问。
2. 只允许白名单目录。
3. 强制限定时间范围和抓取大小。
4. 支持多机并发抓取，但要限制总量。

不建议：

1. 任意执行 shell 命令。
2. 允许用户拼接 grep 命令。
3. 在 prod 上直接全文扫描超大日志文件。

### 7.5 工件管理

职责：

1. 保存脱敏后的日志片段。
2. 保存原始分析输入与输出。
3. 管理短期访问链接。

建议：

1. 使用对象存储，例如 S3 兼容存储。
2. 原始日志仅内部可见。
3. GitHub 上只展示摘要和脱敏片段。
4. 访问链接使用短期签名 URL。

### 7.6 分析引擎

建议分两层：

#### 第一层：规则引擎

用于做可靠、可解释的基础分析：

1. 异常类型聚合
2. 错误关键字匹配
3. 时间窗口内错误计数
4. 同 issue 特征与历史案例匹配
5. 上下游调用失败模式识别

输出内容：

1. 事实证据
2. 统计摘要
3. 明确匹配的规则

#### 第二层：LLM 总结层

用于：

1. 把规则结果整理成可读结论
2. 生成“还缺什么信息”
3. 生成下一步排查建议
4. 对多段证据做摘要

LLM 不应直接负责：

1. 自由决定抓哪些线上日志
2. 自由生成 shell 命令执行到服务器
3. 在证据不足时断言根因

### 7.7 GitHub 回写层

建议回写内容固定模板化：

```md
## DiagBot 初步诊断

状态：已完成初步分析

### 已识别上下文
- project: order-service
- env: prod
- time range: 2026-04-17 10:20 ~ 10:35 UTC+7
- trace_id: abc123

### 事实证据
- 共检索到 27 条相关日志
- 其中 error 级别 3 条
- 主要异常：`database timeout`
- 首次出现时间：2026-04-17 10:23:11 UTC+7

### 初步判断
- 该问题更像数据库连接超时，而非应用逻辑 panic
- 当前证据支持度：中

### 建议下一步
- 检查数据库连接池使用率
- 对比同时间窗口数据库慢查询

### 附件
- 脱敏日志片段：<signed-url>
```

状态标签建议：

1. `diag/pending`
2. `diag/needs-info`
3. `diag/collecting`
4. `diag/analyzed`
5. `diag/manual-review`
6. `diag/failed`

## 8. 数据模型建议

### 8.1 issue_context

```sql
issue_context (
  id bigint primary key,
  repo varchar,
  issue_number int,
  github_issue_id varchar,
  project varchar,
  service varchar,
  environment varchar,
  symptom text,
  time_start timestamp,
  time_end timestamp,
  trace_id varchar,
  request_id varchar,
  user_id varchar,
  status varchar,
  created_at timestamp,
  updated_at timestamp
)
```

### 8.2 diag_job

```sql
diag_job (
  id bigint primary key,
  issue_context_id bigint,
  trigger_type varchar,
  job_status varchar,
  started_at timestamp,
  finished_at timestamp,
  error_message text,
  created_at timestamp
)
```

### 8.3 evidence

```sql
evidence (
  id bigint primary key,
  diag_job_id bigint,
  source_type varchar,
  source_ref varchar,
  host varchar,
  file_path varchar,
  query_expr text,
  snippet text,
  artifact_url text,
  redacted boolean,
  created_at timestamp
)
```

### 8.4 analysis_result

```sql
analysis_result (
  id bigint primary key,
  diag_job_id bigint,
  analyzer_type varchar,
  confidence varchar,
  facts_json jsonb,
  hypothesis_json jsonb,
  recommendation_json jsonb,
  raw_output text,
  created_at timestamp
)
```

### 8.5 project_source_config

```sql
project_source_config (
  id bigint primary key,
  org_name varchar,
  repo_name varchar,
  project varchar,
  environment varchar,
  source_type varchar,
  source_config_json jsonb,
  sensitivity_level varchar,
  approval_policy varchar,
  enabled boolean,
  created_at timestamp,
  updated_at timestamp
)
```

## 9. 核心流程

### 9.1 Issue 提交流程

1. 用户提交 Issue。
2. GitHub Webhook 推送 `issues.opened`。
3. Webhook Handler 校验签名并写入队列。
4. Orchestrator 解析 Issue。
5. 如果字段不完整，设置 `diag/needs-info` 并评论提示补充。
6. 如果字段完整，生成 `diag_job`。
7. 根据 `project + env` 路由到日志源。
8. 执行日志采集。
9. 执行规则分析。
10. 执行 LLM 总结。
11. 上传工件。
12. 更新 GitHub 评论和标签。

### 9.2 人工补充信息流程

1. 用户在 Issue 评论补充 traceId 或时间范围。
2. Webhook 接收 `issue_comment.created`。
3. 评论命令解析器识别到 `/diag rerun` 或字段补充。
4. 新建一个 rerun job。
5. 保留之前的证据和分析历史。

### 9.3 失败重试流程

1. GitHub API 失败重试。
2. 日志源查询失败重试。
3. LLM 调用失败可降级为纯规则分析输出。
4. 对于 prod 环境抓取失败，需要明确记录是权限拒绝还是数据不存在。

## 10. GitHub 设计建议

### 10.1 多仓库分布式模式

你们当前约束是：每个项目仓库自己维护 Issue。

这意味着 GitHub 侧的推荐模式不是“集中式 diag 仓库”，而是：

1. 使用一个组织级 GitHub App。
2. 将 App 安装到选定的项目仓库。
3. 每个项目仓库保留自己的 Issue。
4. 由统一后端接收所有安装仓库的 webhook。
5. 后端根据 `org/repo + issue_number` 识别上下文并执行诊断。

这种模式的优点：

1. 不改变团队原有协作习惯。
2. Issue 仍然和代码仓库、负责人、发布记录在一起。
3. 更容易结合仓库内 runbook、README、历史 issue 做上下文增强。

这种模式的代价：

1. 多仓库模板容易漂移。
2. 标签命名需要统一约束。
3. 各仓库权限差异会增加运维复杂度。

因此建议增加两条组织级规范：

1. 统一使用 `diag/*` 标签命名空间。
2. 统一 issue form 字段 ID，不允许各项目随意改字段键名。

### 10.2 Issue Form

建议至少包含：

1. 项目
2. 环境
3. 时间范围
4. 请求标识类型
5. 标识值
6. 现象描述
7. 严重程度

Issue Form 示例字段：

```yaml
name: Diagnostic Request
description: Submit an issue for automated diagnostics
title: "[diag] <project> <summary>"
labels: ["diag/pending"]
body:
  - type: input
    id: project
    attributes:
      label: Project
    validations:
      required: true

  - type: dropdown
    id: environment
    attributes:
      label: Environment
      options:
        - dev
        - test
        - prod
    validations:
      required: true

  - type: input
    id: time_range
    attributes:
      label: Time Range
      description: "Example: 2026-04-17 10:20 ~ 10:35 UTC+7"
    validations:
      required: true

  - type: dropdown
    id: identifier_type
    attributes:
      label: Identifier Type
      options:
        - trace_id
        - request_id
        - user_id
        - none

  - type: input
    id: identifier_value
    attributes:
      label: Identifier Value

  - type: textarea
    id: symptom
    attributes:
      label: Symptom
    validations:
      required: true
```

对于多仓库模式，Issue Form 有两种维护方式：

1. 每个仓库自己维护一份模板。
2. 使用组织级 `.github` 仓库提供默认模板，让没有自定义模板的仓库继承。

推荐做法：

1. 第一阶段在试点仓库里直接落地相同模板。
2. 后续如果仓库很多，再引入组织级 `.github` 默认模板。
3. 允许个别仓库覆盖展示文案，但不要改字段 ID。

注意：

1. GitHub 的默认 community health files 可以放在组织级 `.github` 仓库中。
2. 但如果某个仓库已经有自己的 `.github/ISSUE_TEMPLATE` 或 `_config.yml`，则不会继承默认 issue template。
3. 因此不能假设组织级模板一定覆盖所有仓库。

### 10.3 Bot 命令

建议支持：

1. `/diag rerun`
2. `/diag status`
3. `/diag collect-logs`
4. `/diag summarize`
5. `/diag require-human-review`

## 11. 安全与合规

这是第一优先级。

### 11.1 权限控制

1. GitHub App 最小权限。
2. 服务器侧只读权限。
3. prod 环境按项目和团队授权。
4. 每次抓取都要记录审计日志。

### 11.2 脱敏策略

需要自动识别并替换：

1. token
2. password
3. session id
4. 手机号
5. 邮箱
6. 身份证号
7. 用户真实姓名等业务敏感字段

### 11.3 输出策略

1. GitHub 评论中不贴原始大段日志。
2. 日志片段长度受限。
3. 原始工件仅内部访问。
4. LLM 输入前先脱敏。

### 11.4 审计

审计信息至少记录：

1. 谁触发了诊断
2. 查了哪个项目和环境
3. 查了哪些主机或日志源
4. 抓取了多少数据
5. 哪些内容被脱敏
6. 结果回写到了哪个 GitHub Issue

## 12. 为什么不建议从多台服务器直接 grep 起步

虽然短期看最简单，但长期问题很大：

1. 配置碎片化严重。
2. 权限和审计复杂。
3. 多机多文件轮转后稳定性差。
4. 查询性能差。
5. 很难支撑后续关联分析和历史知识库。

因此推荐路线是：

1. 第一阶段容忍文件抓取。
2. 但架构上优先按“集中查询接口”抽象。
3. 后续逐步把项目接入中心化日志平台。

## 13. 业界参考与启发

市场上有类似能力，但通常入口是告警/观测平台，而不是 GitHub Issue：

1. Sentry Seer：能自动扫描 issue、补充上下文，甚至推进到修复或生成 PR。
2. Datadog Bits AI SRE：对触发的监控告警做自动调查、生成假设并协调 incident。
3. incident.io AI SRE：连接 telemetry、代码变更和历史事件做调查与建议。
4. Elastic AI Assistant：围绕观测数据和知识库做问答与调查。

这说明：

1. 自动调查是明确存在的产品方向。
2. 真正成熟的方案都建立在统一 telemetry 和知识上下文之上。
3. 如果你们现在的入口必须是 GitHub Issue，那么你们做的是“把 GitHub 变成诊断工单入口”。

## 14. 推荐技术路线

## 14.1 MVP 技术栈建议

后端：

1. 后端固定使用 Go。
2. 适合处理 webhook、并发任务、队列消费、配置管理和日志查询适配器。
3. 建议拆成 `api`、`worker`、`github client`、`analyzer`、`log router` 几个包。

前端：

1. 管理后台固定使用 SvelteKit CSR。
2. 前端职责是配置管理、诊断任务查看、审批、工件浏览和审计检索。
3. 不建议第一版做 SSR，后台页面以登录后使用为主，CSR 足够。
4. 建议通过后端 JSON API 提供数据，前端不直接访问 GitHub 或日志源。

基础设施：

1. GitHub App
2. PostgreSQL
3. Redis / 消息队列
4. S3 兼容对象存储
5. Loki 或现有日志平台

GitHub 组织侧建议：

1. GitHub App 安装在组织下，先只授权试点仓库。
2. 使用 `Only select repositories`，不要一开始授权全部仓库。
3. 监听 `issues`、`issue_comment`、`installation_repositories` 等需要的事件。
4. 统一在后端按 `org/repo` 做路由，而不是假设一个仓库对应一个固定项目。

AI：

1. 第一阶段做“规则分析 + AI 摘要 + AI 解析兜底”
2. AI 只作为辅助解析与总结，不作为唯一事实来源
3. 后续再加案例检索和多轮追问

## 14.2 组件优先顺序

1. GitHub Webhook + Issue Form
2. 项目/环境/日志源配置中心
3. 集中日志查询接口
4. 工件存储和脱敏
5. 规则分析
6. GitHub 评论汇总
7. LLM 总结

## 15. MVP 版本范围

### MVP-1

目标：跑通闭环。

包含：

1. GitHub App 接收 issue opened 事件
2. 支持多个项目仓库的 Issue Form 固定字段解析
3. `org/repo + project + env` 到日志源的配置映射
4. 只支持一种日志源，优先 Loki 或现有日志平台
5. 基于时间范围 + traceId/requestId 查询
6. 规则化摘要
7. 在原始 Issue 下更新一条机器人评论

不包含：

1. SSH 多机抓取
2. 历史案例库
3. 自动修复
4. 多轮问答

### MVP-2

目标：覆盖未集中化日志项目。

新增：

1. SSH/Bastion 文件抓取
2. 脱敏工件上传
3. issue_comment 触发 rerun
4. 人工审批策略

### MVP-3

目标：提升诊断质量。

新增：

1. 历史案例检索
2. 项目 runbook 检索
3. LLM 生成差异化建议
4. 统计报表和成功率分析

## 16. 里程碑建议

### 第 1 周

1. 确定 Issue Form 字段
2. 确定 `org/repo/project/env` 日志源配置格式
3. 明确 1 到 2 个试点仓库和目标链路，例如 `org/order-service-repo -> order-service/prod`

### 第 2 周

1. 完成 GitHub App 和 webhook handler
2. 完成 issue parsing
3. 完成一条日志查询适配器

### 第 3 周

1. 完成规则分析器
2. 完成 GitHub 评论更新
3. 完成基础审计和错误处理

### 第 4 周

1. 接入对象存储
2. 接入脱敏
3. 在 test 环境试运行

### 第 5 到 6 周

1. 接入第二类日志源
2. 增加 issue_comment rerun
3. 增加 LLM 总结

## 17. 关键风险

1. Issue 信息不完整，导致无法定位。
2. 日志没有统一标签，导致检索成本高。
3. 多机和多文件轮转导致抓取结果不稳定。
4. 生产环境日志存在敏感信息泄露风险。
5. LLM 输出过度自信，误导排查方向。
6. GitHub 评论过于频繁导致噪音大或触发限流。
7. 多仓库 Issue Form 和标签不一致，导致解析失败或路由错误。

## 18. 决策建议

如果你现在马上要开始做，我建议：

1. 不要把“多台服务器抓文件”设计成主路径，只作为兜底路径。
2. 先限定 1 到 2 个项目试点。
3. 先限定一种日志来源。
4. 先做组织级 GitHub App，但只安装到试点仓库。
5. 先做机器人汇总评论，不做大量分散评论。
6. 先统一多仓库的模板字段和标签命名。
7. 先做规则引擎，再接 LLM。
8. 生产环境默认开启审批和脱敏。

## 19. 我建议的第一版落地定义

第一版只回答三个问题：

1. 这个 Issue 对应哪个项目和环境。
2. 这个时间窗口里有没有相关错误证据。
3. 这些证据最像哪一类常见问题。

只要这三个问题能稳定回答，系统就已经有实际价值。后面再做多源关联、知识库和自动修复，成功率会高很多。
