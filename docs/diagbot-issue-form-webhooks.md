# DiagBot Issue Form 与 Webhook 解析规范

## 1. 目标

这份文档定义三件事：

1. 各项目仓库应该如何放置和维护 DiagBot 的 Issue Form。
2. 后端应该怎样把 issue body 解析成结构化字段。
3. GitHub webhook 应该订阅哪些事件、如何做事件过滤、如何回写评论。

## 2. GitHub 侧已知约束

### 2.1 Issue Form 的最终存储不是结构化 JSON

GitHub 官方文档说明：

1. Issue Form 用 YAML 定义。
2. 用户填写后，响应会转换成 issue body markdown。
3. 用户创建后仍可继续编辑 issue。

这意味着：

1. 后端不能假设能直接拿到原始 form JSON。
2. 后端解析必须基于 markdown section 和 repo 配置。
3. 解析逻辑必须容忍字段顺序变化、空值和用户手工编辑。

文档：<https://docs.github.com/communities/using-templates-to-encourage-useful-issues-and-pull-requests/syntax-for-issue-forms>

### 2.2 组织级默认模板可以做，但不能强制覆盖所有仓库

GitHub 官方文档说明：

1. 可以在组织级 `.github` 仓库中放默认 issue template。
2. 但如果目标仓库自己已有 `.github/ISSUE_TEMPLATE` 或 `config.yml`，默认模板不会生效。

因此：

1. 组织级 `.github` 只能作为默认模板分发方式。
2. 真正的 parser contract 仍然要靠字段 heading 和 repo 配置。

文档：

1. <https://docs.github.com/en/github/building-a-strong-community/creating-a-default-community-health-file>
2. <https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/configuring-issue-templates-for-your-repository>

## 3. 仓库内文件布局

每个业务仓库建议放置：

```text
.github/
  ISSUE_TEMPLATE/
    01-diagnostic-request.yml
    config.yml
```

如果仓库已经有其他 issue template，也建议保留 `01-` 这种前缀，以便在 GitHub 模板选择器中靠前展示。GitHub 官方文档说明模板按文件名字母序排列。  
文档：<https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/configuring-issue-templates-for-your-repository>

## 4. 标签规范

建议所有仓库统一创建这些标签：

1. `diag/pending`
2. `diag/needs-info`
3. `diag/collecting`
4. `diag/analyzed`
5. `diag/manual-review`
6. `diag/failed`

原因：

1. 统一 parser 和回写逻辑。
2. 方便跨仓库统计。
3. 便于根据 label 触发补充动作。

## 5. 推荐 Issue Form 模板

### 5.1 设计原则

1. 如果仓库只对应一个项目，`project` 字段可以省略。
2. `environment` 必须是枚举值。
3. `time_range` 必须要求填写。
4. `identifier_type` 和 `identifier_value` 分开，避免把意义混在同一个文本框里。
5. `symptom` 用自然语言描述现象，不要求用户直接下结论。

### 5.2 推荐模板

```yaml
name: Diagnostic Request
description: Request automated diagnostics for this repository
title: "[diag] "
labels:
  - diag/pending
body:
  - type: markdown
    attributes:
      value: |
        Please provide the minimum information needed for automated diagnostics.
        Do not paste production secrets into this issue.

  - type: dropdown
    id: environment
    attributes:
      label: Environment
      description: Select the environment where the issue happened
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
      placeholder: "2026-04-17 10:20 ~ 10:35 UTC+7"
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
        - order_id
        - none
    validations:
      required: true

  - type: input
    id: identifier_value
    attributes:
      label: Identifier Value
      description: Leave empty only if Identifier Type is none

  - type: dropdown
    id: severity
    attributes:
      label: Severity
      options:
        - sev4
        - sev3
        - sev2
        - sev1
    validations:
      required: true

  - type: textarea
    id: symptom
    attributes:
      label: Symptom
      description: Describe the observed behavior and impact
      placeholder: "Example: POST /api/orders returned 500 for three users"
    validations:
      required: true

  - type: textarea
    id: extra_context
    attributes:
      label: Extra Context
      description: Optional links, screenshots, rollout info, or related PRs
```

### 5.3 模板选择器配置

```yaml
blank_issues_enabled: false
contact_links:
  - name: Security report
    url: https://example.com/security
    about: Report security issues through the approved channel
```

## 6. 解析契约

### 6.1 规范字段

后端统一输出以下规范字段：

```json
{
  "project": "order-service",
  "environment": "prod",
  "time_range": {
    "start": "2026-04-17T10:20:00+07:00",
    "end": "2026-04-17T10:35:00+07:00"
  },
  "identifier_type": "trace_id",
  "identifier_value": "abc123",
  "severity": "sev2",
  "symptom": "POST /api/orders returned 500 for three users",
  "extra_context": "deploy at 10:10 UTC+7"
}
```

### 6.2 markdown section 解析规则

推荐算法：

1. 将 issue body 按 markdown heading 分段，优先识别 `### `。
2. heading 文本做 normalization：
   - trim 空格
   - 转小写
   - 去掉中英文冒号
3. 用 repo 配置中的 `field_aliases` 做字段映射。
4. 当前 heading 到下一个 heading 之间的文本，作为该字段值。
5. 对 `_No response_`、空 code fence、空白字符串统一视为空值。
6. 如果没匹配到 heading，再尝试 repo 级 fallback regex。

### 6.3 heading 规范

最稳的方式不是依赖 `id`，而是冻结 label 文案。  
建议所有试点仓库的 heading 统一为：

1. `Environment`
2. `Time Range`
3. `Identifier Type`
4. `Identifier Value`
5. `Severity`
6. `Symptom`
7. `Extra Context`

如果确实要用中文展示，也要在 repo 配置里声明 alias，例如：

```yaml
field_aliases:
  environment:
    - Environment
    - 环境
  time_range:
    - Time Range
    - 时间范围
```

### 6.4 repo 默认值规则

如果 repo 配置了：

```yaml
default_project: order-service
```

则：

1. issue body 中没有 `project` 也能成功解析。
2. 解析结果里的 `project` 直接取 repo 默认值。

### 6.5 时间范围规则

建议第一版只接受下面几种格式：

1. `2026-04-17 10:20 ~ 10:35 UTC+7`
2. `2026-04-17T10:20:00+07:00 ~ 2026-04-17T10:35:00+07:00`
3. `last 30m`

后端统一转换为绝对时间。

如果用户只写一个时间点，默认扩成：

1. `start = t - 10m`
2. `end = t + 10m`

### 6.6 标识字段规则

第一版只建议支持：

1. `trace_id`
2. `request_id`
3. `user_id`
4. `order_id`
5. `none`

如果 `identifier_type != none` 且值为空，直接进入 `needs_info`。

### 6.7 是否可以用 AI 来解析

可以，但推荐模式是：

1. 规则解析为主
2. AI 解析为辅
3. 所有 AI 输出都必须再经过 schema 校验和权限校验

推荐把 AI 用在这几类场景：

1. 用户没有严格按模板填写，heading 丢失或顺序错乱
2. 时间范围写成自然语言，例如“今天上午 10 点左右”
3. `identifier_type` 没选，但 symptom 里提到了 `traceId=...`
4. 需要判断该 issue 更像“需要抓日志”还是“信息不足先追问”
5. 需要把多段自由文本归一成固定字段

不建议把 AI 用在这几类场景：

1. 直接决定是否访问 `prod` 日志
2. 证据不足时硬推断根因
3. 直接生成并执行服务器命令
4. 绕过 repo 配置和审批策略

推荐的解析流水线：

1. 先运行规则 parser
2. 如果缺字段或解析置信度低，再调用 AI parser
3. AI 输出必须是固定 JSON schema
4. JSON schema 校验通过后，再进入业务校验
5. 如果仍缺关键字段，进入 `needs_info`

AI parser 的输入建议：

```json
{
  "repo": "acme/order-service",
  "title": "[diag] order creation failed",
  "body_markdown": "### Environment\nprod\n\n### Symptom\nPOST /api/orders returned 500",
  "field_aliases": {
    "environment": ["Environment", "Env", "环境"],
    "time_range": ["Time Range", "时间范围"],
    "identifier_type": ["Identifier Type"],
    "identifier_value": ["Identifier Value"],
    "severity": ["Severity"],
    "symptom": ["Symptom", "现象描述"]
  },
  "default_project": "order-service",
  "allowed_environments": ["dev", "test", "prod"],
  "allowed_identifier_types": ["trace_id", "request_id", "user_id", "order_id", "none"]
}
```

AI parser 的输出建议强制为：

```json
{
  "project": "order-service",
  "environment": "prod",
  "time_range_raw": "today around 10am UTC+7",
  "time_range": {
    "start": "2026-04-17T09:50:00+07:00",
    "end": "2026-04-17T10:10:00+07:00"
  },
  "identifier_type": "none",
  "identifier_value": "",
  "severity": "sev3",
  "symptom": "POST /api/orders returned 500",
  "extra_context": "",
  "needs_log_collection": true,
  "missing_fields": [],
  "confidence": 0.84
}
```

落地约束：

1. `confidence < 0.8` 时，不要自动抓 `prod`
2. AI 解析出的枚举值必须属于允许集合
3. AI 解析出的时间范围必须在合理窗口内，例如不超过最近 7 天
4. AI 只能补字段，不能提升权限
5. issue 原文和 AI 结果都要保留审计记录

工程实现建议：

1. 在 Go 后端里把 parser 拆成 `ruleParser` 和 `aiParser`
2. `ruleParser` 返回 `parsed_fields + missing_fields + confidence`
3. `aiParser` 只在规则失败或半成功时触发
4. 最终统一由 `validator` 做 schema 和 policy 校验

这样做的好处是：

1. 模板稳定时不浪费 AI 调用
2. 模板被用户改坏时也有兜底能力
3. AI 出错时不会直接把系统带偏

## 7. Webhook 订阅范围

### 7.1 必须订阅

建议 GitHub App 至少订阅：

1. `issues`
2. `issue_comment`
3. `installation_repositories`

说明：

1. `issues` 用于处理 issue 创建、编辑、重开、关闭、label 变化。
2. `issue_comment` 用于处理 `/diag rerun` 这类命令。
3. `installation_repositories` 用于感知 App 被加到或移出哪些仓库。

GitHub 官方文档：

1. Webhooks with GitHub Apps: <https://docs.github.com/apps/creating-github-apps/registering-a-github-app/using-webhooks-with-github-apps>
2. Webhook events and payloads: <https://docs.github.com/en/webhooks/webhook-events-and-payloads>

### 7.2 `issues` 事件处理规则

第一版建议只处理这些 action：

1. `opened`
2. `edited`
3. `reopened`
4. `closed`
5. `labeled`
6. `unlabeled`

处理建议：

1. `opened`
   解析字段并启动首轮 run。
2. `edited`
   如果 body 或 title 变化，则重新解析；只有结构化字段变化才重跑。
3. `reopened`
   重置状态并允许 rerun。
4. `closed`
   关闭 issue 状态，不再自动新建 run。
5. `labeled` / `unlabeled`
   默认只更新状态，不直接触发重跑。

### 7.3 `issue_comment` 事件处理规则

GitHub 官方文档说明，`issue_comment` 会同时作用于 issue 和 pull request comment。  
因此必须先过滤：

1. 如果 payload 中存在 `issue.pull_request`，说明这是 PR comment，直接忽略。
2. 只处理纯 issue comment。

第一版只处理 `action = created`。  
`edited` 和 `deleted` 暂时忽略。

支持命令：

1. `/diag status`
2. `/diag rerun`
3. `/diag summarize`
4. `/diag require-human-review`

### 7.4 `installation_repositories`

用途：

1. App 新增到仓库时自动建立 `repo_binding`
2. App 从仓库移除时禁用该 repo 的自动处理

## 8. Webhook 安全与幂等

### 8.1 必须验证签名

GitHub 官方文档要求接收端验证 `X-Hub-Signature-256`。  
文档：<https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries>

校验规则：

1. 用原始 request body 计算 HMAC SHA-256
2. 与 header 中的 `X-Hub-Signature-256` 做常量时间比较
3. 验证失败直接返回 `401`

### 8.2 必须记录 `X-GitHub-Delivery`

`X-GitHub-Delivery` 作为幂等键。  
同一个 delivery 重投递时不应重复建 run。

### 8.3 接收和处理分离

GitHub 官方文档建议高流量生产环境采用异步处理和队列。  
所以接收层只做：

1. 验签
2. 轻量字段抽取
3. 入库
4. 投递队列
5. 立即返回 `2xx`

## 9. 最小 payload 提取规范

后端统一从 webhook payload 中抽取以下字段：

```json
{
  "delivery_id": "uuid-from-header",
  "event_name": "issues",
  "action": "opened",
  "installation_id": 987654,
  "org_name": "acme",
  "repo_name": "order-service",
  "issue_number": 123,
  "github_issue_id": 456789,
  "issue_node_id": "I_kwDO...",
  "sender_login": "alice",
  "title": "[diag] order creation failed",
  "body": "### Environment\nprod\n\n### Time Range\n2026-04-17 10:20 ~ 10:35 UTC+7",
  "comment_body": null,
  "comment_id": null,
  "is_pull_request_comment": false
}
```

对于 `issue_comment.created`：

```json
{
  "event_name": "issue_comment",
  "action": "created",
  "comment_body": "/diag rerun",
  "comment_id": 123456789
}
```

## 10. 回写规则

### 10.1 汇总评论

每个 issue 只维护一条 bot 汇总评论。

原因：

1. 降低通知噪音
2. 便于持续更新状态
3. 降低 GitHub comment API 的速率风险

GitHub 官方文档明确指出，频繁创建 comment 可能触发 secondary rate limiting。  
文档：<https://docs.github.com/en/rest/issues/comments>

### 10.2 标签更新

建议映射如下：

1. `pending` -> `diag/pending`
2. `needs_info` -> `diag/needs-info`
3. `collecting` -> `diag/collecting`
4. `analyzed` -> `diag/analyzed`
5. `manual_review` -> `diag/manual-review`
6. `failed` -> `diag/failed`

更新规则：

1. 始终移除旧的 diag 状态标签
2. 再添加新的单个状态标签
3. 不改动非 diag 标签

## 11. 失败处理

### 11.1 解析失败

进入 `diag/needs-info`，并回写固定模板：

```md
DiagBot could not start diagnostics because required fields are missing or invalid.

Please update the issue with:
- Environment
- Time Range
- Identifier Type and Value, or explicitly choose `none`
- Symptom
```

### 11.2 权限不足

如果 issue 请求 `prod` 诊断，但触发人不在允许团队中：

1. 不直接抓日志
2. 状态进入 `awaiting_approval` 或 `manual_review`
3. 回写“已收到请求，但需要授权审批”

### 11.3 证据不足

证据不足不是失败。  
应该进入 `manual_review` 或 `analyzed`，并明确写：

1. 查了哪些范围
2. 找到了什么
3. 没找到什么
4. 建议补充什么

## 12. 试点仓库上线清单

对每个试点仓库，至少完成：

1. 创建统一的 `01-diagnostic-request.yml`
2. 创建 `config.yml` 并关闭 blank issues
3. 创建全部 `diag/*` 标签
4. 在 DiagBot 配置里添加 repo binding
5. 验证该仓库已被 GitHub App 安装
6. 提交一条 test issue 验证 webhook 和 parser

## 13. 相关官方资料

1. Issue Forms 语法：<https://docs.github.com/communities/using-templates-to-encourage-useful-issues-and-pull-requests/syntax-for-issue-forms>
2. 配置 issue templates：<https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/configuring-issue-templates-for-your-repository>
3. 默认 community health files：<https://docs.github.com/en/github/building-a-strong-community/creating-a-default-community-health-file>
4. GitHub App Webhook：<https://docs.github.com/apps/creating-github-apps/registering-a-github-app/using-webhooks-with-github-apps>
5. Webhook 验签：<https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries>
6. Webhook events and payloads：<https://docs.github.com/en/webhooks/webhook-events-and-payloads>
7. Issue comments API：<https://docs.github.com/en/rest/issues/comments>
