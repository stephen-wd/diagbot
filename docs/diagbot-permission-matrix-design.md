# DiagBot 权限矩阵设计

## 1. 目标

这份文档从高级产品设计师和高级产品架构师的视角，定义 DiagBot 在多项目、多环境、带原始日志与审批链路场景下的权限模型。

设计目标不是只解决“谁能登录”，而是同时回答下面四个问题：

1. 谁能看到哪些项目、仓库、Issue 和证据。
2. 谁能读取摘要、脱敏日志、原始 artifact。
3. 谁能发起诊断操作、谁能审批高风险动作。
4. 系统如何在产品、数据和审计三个层面保证最小权限原则成立。

## 2. 当前实现与差距

当前代码已经具备一版最小可用权限控制：

1. `Basic Auth` 身份认证。
2. `allowed_projects / allowed_repos` 级别的可见性过滤。
3. Issue、evidence、artifact、dashboard、approvals 等接口都已接入范围过滤。

这版实现适合作为试点期 MVP，但还不构成成熟权限矩阵，主要缺口在：

1. 只有“能不能看项目”，没有“能看哪些数据层级”。
2. 只有粗粒度可见性，没有“动作权限”和“审批权限”。
3. 没有把 `dev/test` 与 `prod` 环境分开建模。
4. 没有把摘要、脱敏日志、原始 artifact 做数据敏感度分层。
5. 没有临时授权、双人审批、时间受限访问等高风险控制。
6. 还没有一套清晰的产品内权限心智模型与 UI 呈现方式。

## 3. 设计原则

### 3.1 默认拒绝

所有读取、下载、执行、审批操作都应默认拒绝。没有明确授权时，系统不能“先查到数据，再由前端隐藏”。

### 3.2 按项目授权，而不是按页面授权

DiagBot 服务的是多个项目。用户心智模型应是“我能访问哪些项目”，而不是“我能点哪些菜单”。

页面权限只是资源权限的投影，不能反过来成为主模型。

### 3.3 读写分离

下面几类能力必须拆开：

1. 看 Issue 元数据。
2. 看 AI 摘要和脱敏证据。
3. 下载原始 artifact。
4. 发起重新采集、扩时间窗口、重新分析。
5. 审批 `prod` 采集和敏感访问。
6. 编辑配置和管理权限。

### 3.4 环境分级

`prod` 不应沿用 `dev/test` 的访问和执行规则。任何涉及 `prod` 的原始日志读取、扩大时间窗口、重新采集都应被单独建模。

### 3.5 数据分级

摘要、脱敏证据、原始日志对业务的敏感度不同，必须做分层授权。

### 3.6 全链路审计

敏感读取和高风险操作必须具备完整审计：

1. 谁访问的。
2. 在什么时间访问的。
3. 访问了哪个资源。
4. 触发原因是什么。
5. 是直接授权还是审批后授权。
6. 是否导出或下载了原始数据。

## 4. 授权对象模型

建议将 DiagBot 的资源层级固定为：

```text
workspace -> org -> project -> repo -> environment -> issue -> evidence -> artifact
```

其中：

1. `project` 是主要授权单元，代表业务项目。
2. `repo` 是授权兼容层，用于处理一个项目绑定多个仓库、或旧配置先按仓库管控的场景。
3. `environment` 用于区分 `dev/test/prod` 的策略差异。
4. `issue/evidence/artifact` 是落到用户感知层的具体资源。

补充约束：

1. `evidence` 和 `artifact` 必须是可单独授权的资源实例，不能只当作 `issue` 的附属字段。
2. 临时授权和审批应优先绑定到最小必要资源实例，避免“一次审批放开整条 issue”。
3. 主体标识必须使用稳定 canonical key，而不是直接把邮箱当长期主键。

推荐主体 key 规范：

1. `user:google:{sub}`
2. `user:local:{username}`
3. `group:github:{org}/{team_slug}`
4. `group:workspace:{group_email}`

说明：

1. `email` 可以作为登录别名和展示字段。
2. 运行时授权绑定、审批记录和审计记录应尽量落在 canonical principal 上。

## 5. 资源类型与动作模型

### 5.1 资源类型

建议把资源拆成以下类别：

1. `issue_metadata`
   标题、状态、仓库、提交人、时间、Evidence 数量等。
2. `issue_body`
   原始 GitHub Issue 正文。
3. `evidence_summary`
   AI 摘要、命中规则、状态、原因判断。
4. `evidence_redacted`
   脱敏后的日志片段、脱敏 artifact、结构化字段。
5. `artifact_raw`
   原始日志文件、未脱敏文本、原始下载链接。
6. `operation`
   重跑、扩时间窗口、重新分析、重新采集。
7. `approval`
   对 `prod` 或高敏行为的审批流程。
8. `config`
   项目配置、parser、日志源、保留策略、审批策略。
9. `audit_log`
   审计记录、访问记录、审批记录。
10. `access_admin`
   角色、组、绑定关系、权限分配。

### 5.2 动作模型

每类资源建议支持标准动作集：

1. `read`
2. `list`
3. `download`
4. `request`
5. `execute`
6. `approve`
7. `edit`
8. `grant`

示例：

1. `issue_metadata.list`
2. `artifact_raw.download`
3. `operation.request`
4. `operation.execute`
5. `approval.approve`
6. `config.edit`

补充要求：

1. `operation.request` 和 `operation.execute` 不能只按 `project/env` 判定。
2. 对诊断类操作，授权对象还应带请求快照或指纹，例如：
   - `source_ref`
   - `targets`
   - `start_at/end_at`
   - `query`
   - `operation_kind`
3. 审批和 JIT 授权应绑定到具体 `OperationRef`，避免同一 scope 下的低风险申请被复用到更高风险操作。

## 6. 范围模型

每个权限绑定都应该显式带 scope。建议支持的 scope 结构：

```text
workspace/*
org/{org}
project/{project}
repo/{org}/{repo}
project/{project}/env/{environment}
repo/{org}/{repo}/env/{environment}
issue/{org}/{repo}/{number}
evidence/{evidence_id}
artifact/{evidence_id}
```

设计要求：

1. 授权应尽量挂在 `project` 层，不建议大量直接绑到单个 `issue`。
2. `repo` scope 只用于兼容特殊场景。
3. `environment` scope 用于把 `prod` 权限和 `dev/test` 拆开。
4. `issue` scope 只应用于临时授权或例外场景。
5. `evidence/artifact` scope 应用于单次审批、JIT 授权和细粒度敏感访问控制。
6. 访问原始 artifact 时，优先以资源实例 scope 判定，而不是只继承 issue 可见性。

## 7. 数据敏感级别

建议定义 4 级数据敏感度：

| 级别 | 名称 | 内容 |
| --- | --- | --- |
| `L0` | 元数据 | issue 标题、状态、时间、repo、evidence 数量 |
| `L1` | 摘要数据 | AI 摘要、规则命中、状态、建议 |
| `L2` | 脱敏证据 | 脱敏日志片段、脱敏 artifact、结构化字段 |
| `L3` | 原始数据 | 原始 artifact、原始日志、未脱敏文本 |

默认策略建议：

1. 普通研发用户默认可到 `L1`。
2. 排障角色默认可到 `L2`。
3. `L3` 只能在明确授权下开放。
4. `prod + L3` 默认应进入申请或审批流程。

## 8. 角色设计

不要直接把“研发 / SRE / 平台管理员”写死成唯一角色，而应设计“能力角色模板”。

推荐系统内置以下角色：

### 8.1 `viewer`

适用对象：普通研发、QA、产品支持人员。

能力：

1. 看自己范围内的 Issue 列表。
2. 看 Issue 摘要。
3. 看有限的上下文和状态。
4. 不能看原始 artifact。
5. 不能执行诊断动作。

### 8.2 `investigator`

适用对象：项目研发骨干、一线排障人员。

能力：

1. 看范围内摘要和脱敏证据。
2. 对高敏数据发起访问申请。
3. 不能直接审批 `prod`。

### 8.3 `operator`

适用对象：项目 SRE、值班工程师。

能力：

1. 发起和执行非 `prod` 诊断操作。
2. 查看范围内脱敏证据。
3. 可以请求 `prod` 采集，但不能自批。

### 8.4 `approver`

适用对象：项目负责人、SRE Lead、安全授权人。

能力：

1. 审批 `prod` 采集。
2. 审批高敏访问。
3. 查看审批和访问记录。
4. 不必天然拥有全量原始日志读取权。

### 8.5 `project_admin`

适用对象：项目级管理员。

能力：

1. 管理项目内成员绑定。
2. 调整项目级配置。
3. 配置默认审批链。
4. 查看项目级审计。

### 8.6 `platform_ops`

适用对象：平台运维、DiagBot 系统运营者。

能力：

1. 查看全局运行状态、队列、解析质量。
2. 查看跨项目统计。
3. 默认不直接拥有业务原始日志读取权。

### 8.7 `auditor`

适用对象：安全、法务、内控。

能力：

1. 读取审计日志。
2. 查看审批记录。
3. 基于授权查看敏感访问行为。
4. 一般不执行诊断动作。

### 8.8 `platform_admin`

适用对象：平台最高管理员。

能力：

1. 全局配置与权限管理。
2. 全局审计查看。
3. 应急处理最高权限。

## 9. 默认读取权限矩阵

| 角色 | 项目可见性 | Issue 元数据 | 摘要/脱敏证据 | 原始 artifact | 全局运营页 | 审计日志 |
| --- | --- | --- | --- | --- | --- | --- |
| `viewer` | 范围内 | 是 | 到 `L1` | 否 | 否 | 否 |
| `investigator` | 范围内 | 是 | 到 `L2` | 非 `prod` 可受策略控制，`prod` 需申请 | 否 | 否 |
| `operator` | 范围内 | 是 | 到 `L2` | 非 `prod` 可受策略控制，`prod` 需申请 | 范围内运行态 | 否 |
| `approver` | 范围内 | 是 | 到 `L2` | 仅在审批单或授权上下文内可读 | 范围内审批态 | 范围内 |
| `project_admin` | 范围内 | 是 | 到 `L2` | 按项目策略控制 | 范围内 | 范围内 |
| `platform_ops` | 全局 | 是 | 到 `L1/L2`，取决于策略 | 默认否 | 全局 | 否 |
| `auditor` | 审计范围内 | 是 | 按审计策略 | 仅审计授权场景 | 全局只读 | 是 |
| `platform_admin` | 全局 | 是 | 到 `L3` | 是 | 全局 | 是 |

关键产品决策：

1. `platform_ops` 不应因“看全局运行态”而自动获得所有业务原始日志读取权。
2. `approver` 不应因“能审批”而自动成为全量敏感数据读者。
3. 摘要和原始 artifact 的权限必须分开。

## 10. 默认操作权限矩阵

| 角色 | 发起请求 | 执行非 prod 操作 | 请求 prod 采集 | 审批 prod 采集 | 配置编辑 | 权限管理 |
| --- | --- | --- | --- | --- | --- | --- |
| `viewer` | 可请求 | 否 | 否 | 否 | 否 | 否 |
| `investigator` | 可请求 | 否 | 可请求 | 否 | 否 | 否 |
| `operator` | 可请求 | 范围内可执行 | 可请求 | 否 | 否 | 否 |
| `approver` | 否 | 否 | 否 | 范围内可审批 | 否 | 否 |
| `project_admin` | 范围内可请求 | 按策略可执行 | 可请求 | 可配置审批链 | 项目级可编辑 | 项目级可管理 |
| `platform_ops` | 全局可请求 | 平台级可执行 | 可请求 | 否 | 有限写 | 否 |
| `auditor` | 否 | 否 | 否 | 否 | 否 | 否 |
| `platform_admin` | 全部 | 全部 | 全部 | 全部 | 全部 | 全部 |

说明：

1. “发起请求”表示用户可以提出操作申请，但未必能直接执行。
2. `operation.request` 与 `operation.execute` 必须是不同权限。
3. `prod` 相关动作必须和非 `prod` 分开授权。

## 11. 审批与临时授权

### 11.1 适用场景

以下行为建议进入审批或临时授权流程：

1. 读取 `prod` 原始 artifact。
2. 扩大 `prod` 时间窗口。
3. 对 `prod` 重新采集。
4. 超出用户默认项目范围的例外访问。
5. 导出高敏原始日志。

### 11.2 建议机制

建议支持 `JIT` 授权，即 Just-In-Time 临时授权：

1. 访问前申请。
2. 审批后获得短时权限。
3. 权限附带 `expires_at`。
4. 到期自动回收。

### 11.3 审批规则

建议默认支持：

1. 申请理由必填。
2. 申请人与审批人不能是同一人。
3. `prod + L3` 默认采用双人审批。
4. 审批决策和访问结果必须写入审计。

## 12. 审计要求

以下事件必须记录：

1. 登录成功与失败。
2. 敏感资源读取。
3. artifact 下载。
4. 操作请求、执行、失败。
5. 审批申请、审批通过、审批拒绝。
6. 配置变更。
7. 权限变更。

建议审计字段：

1. `actor`
2. `subject_type`
3. `action`
4. `resource_type`
5. `resource_id`
6. `scope`
7. `environment`
8. `data_class`
9. `reason`
10. `request_id`
11. `result`
12. `created_at`

## 13. 产品交互建议

权限模型必须在 UI 上有对应表达，否则用户会感觉系统“忽然少了功能”。

### 13.1 导航与首页

1. 登录后默认进入“我可访问的项目”或“我的 Issues”。
2. 全局 `All Issues` 只对有全局范围权限的角色显示。
3. `Operations`、`Config`、`Audit` 只对具备相应能力的角色显示。

### 13.2 列表与统计

1. 所有列表、搜索、计数、统计都必须基于用户可见范围。
2. 不能泄露不可见项目的 issue 数、evidence 数或 repo 名称。

### 13.3 锁定态与申请态

对于“用户能看到 issue，但不能读取原始 artifact”的场景，建议表现为：

1. Issue 详情可见。
2. 原始 artifact 区块显示锁定态。
3. CTA 明确写为“申请访问”或“申请下载原始日志”。
4. 审批状态、审批人、授权到期时间要可见。

### 13.4 项目切换器

项目切换器只能显示用户有权限的项目，避免“看到项目名但点不开”的糟糕体验。

## 14. 推荐的配置与数据模型演进

当前 `viewers` 结构如下：

1. `username`
2. `password / password_env`
3. `allow_all`
4. `allowed_projects`
5. `allowed_repos`

这适合作为 MVP，但建议逐步演进到如下模型：

```yaml
global:
  security:
    providers:
      - type: basic_auth
      - type: oidc

    roles:
      - key: viewer
      - key: investigator
      - key: operator
      - key: approver
      - key: project_admin
      - key: platform_ops
      - key: auditor
      - key: platform_admin

    subjects:
      - type: user
        key: user:google:00u123alice
      - type: group
        key: group:github:acme/team-order
      - type: group
        key: group:workspace:sre-leads@example.com

    bindings:
      - subject: user:google:00u123alice
        role: viewer
        scope: project/order-service
      - subject: group:github:acme/team-order
        role: operator
        scope: project/order-service/env/test
      - subject: group:workspace:sre-leads@example.com
        role: approver
        scope: project/order-service/env/prod

    policies:
      data_access:
        prod_raw_requires_approval: true
        jit_ttl_minutes: 60
        dual_approval_for_prod_raw: true
```

如果后端要落库，建议至少有以下表：

1. `subjects`
2. `groups`
3. `group_members`
4. `roles`
5. `role_bindings`
6. `access_policies`
7. `approval_requests`
8. `approval_decisions`
9. `audit_events`

真相源约束：

1. 数据库是运行时授权真相源。
2. YAML 只用于 bootstrap、break-glass、本地开发和静态默认值。
3. 当数据库与 YAML 同时存在绑定时，应以数据库为准。
4. 撤权、临时授权过期、审批状态变更不能只改 YAML。

## 15. 授权判定链路

服务端建议统一走一条授权链，而不是每个 handler 自己拼过滤条件：

1. 认证身份。
2. 解析用户和组。
3. 合并所有 role binding。
4. 根据目标资源解析实际 scope。
5. 解析资源实例、请求快照和操作指纹。
6. 根据 `action + scope + env + data_class + resource_instance + request_fingerprint` 做授权判定。
7. 对需要审批的请求检查授权单是否存在、对象是否匹配且未过期。
8. 对命中的 JIT grant 校验 scope、资源实例和请求快照是否一致。
9. 记录审计事件。
10. 最后才访问业务数据。

这条链路应尽量在应用层统一实现，避免出现“列表页过滤了，下载接口漏了”的问题。

## 16. 返回码与暴露策略

建议统一约定：

1. 完全无权知道资源存在时，返回 `404`。
2. 已知资源存在但无执行权限时，返回 `403`。
3. 未登录或认证失败时，返回 `401`。

补充规则：

1. 对直接对象抓取接口，例如 `/evidence/{id}/artifact` 这类可枚举资源入口，默认仍应返回 `404`，避免存在性探测。
2. 只有在用户已被授权进入父资源上下文，且系统明确允许暴露“资源存在但被锁定”时，才返回 `403` 并展示申请入口。
3. 同一类资源在列表页、详情页、下载接口上的暴露策略必须一致，不能前端显示“可申请”，后端接口却泄露存在性。

适用示例：

1. 用户完全无权访问某项目的 Issue 详情，返回 `404`。
2. 用户可以看该 Issue 的详情页，在详情页上下文中点击“下载原始 artifact”但无下载权，返回 `403`，并在 UI 上展示申请入口。
3. 用户直接访问猜测出来的 artifact 下载链接，若系统不希望暴露资源存在，应返回 `404`。

## 17. 分阶段落地建议

### P0：从“可见性过滤”升级到“角色 + scope”

目标：

1. 保留当前 `Basic Auth`。
2. 从 `viewer` 扩展到 `viewer / investigator / operator / approver / platform_admin`。
3. 权限判断正式引入 `action` 概念。

### P1：引入环境和数据敏感级别

目标：

1. 将 `prod` 和 `dev/test` 分开授权。
2. 将 `summary / redacted / raw artifact` 分层授权。
3. 原始 artifact 下载纳入独立权限。

### P2：引入审批与临时授权

目标：

1. `prod` 原始数据访问进入审批流。
2. 支持 JIT 短时授权。
3. 支持申请、审批、到期回收。

### P3：接入企业身份源

目标：

1. 接入 `OIDC / SSO`。
2. 支持 GitHub Team、企业组、邮箱域映射。
3. 将 `Basic Auth` 降级为开发和应急模式。

### P4：完善合规能力

目标：

1. 审计检索。
2. 双人审批。
3. 导出治理。
4. 高敏行为告警。

## 18. 一句话结论

DiagBot 的权限矩阵不能停留在“这个用户能看哪些 repo”。更合适的成熟模型应是：

`角色模板 + 项目/环境范围 + 数据敏感级别 + 动作权限 + 审批与审计`

只有把这五层同时建模，产品才能既适合多项目协作，也能安全承载 `prod` 日志与原始 artifact 的访问场景。
