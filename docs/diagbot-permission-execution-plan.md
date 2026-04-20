# DiagBot 权限矩阵执行方案

## 1. 目标

这份执行方案基于 [DiagBot 权限矩阵设计](./diagbot-permission-matrix-design.md)，将权限设计从文档层落到产品、配置、后端、前端和运维发布层。

目标不是一次性做完“企业级 IAM”，而是在不阻塞试点主链路的前提下，分阶段完成：

1. 从当前 `viewer + allowed_projects/allowed_repos` 的 MVP，升级为 `role + scope + action`。
2. 把 `prod` 与 `dev/test`、`summary` 与 `raw artifact` 的边界真正做实。
3. 在不破坏现有 Issue 主链路的前提下，逐步引入审批、临时授权、审计与 SSO。

## 2. 当前基线

截至当前代码，已经完成的权限相关能力：

1. `done` `Basic Auth` 身份认证。
2. `done` 基于 `allowed_projects / allowed_repos` 的项目可见性过滤。
3. `done` Issue 列表、Issue 详情、artifact 下载、dashboard、approvals 的基础范围过滤。
4. `done` 未授权 Issue 和 artifact 返回 `404`。
5. `done` 前端不再在 `401/403` 时回退成示例数据。

这意味着我们不需要“从零开始做权限”，而是要在现有 MVP 上做结构化升级。

## 3. 执行原则

### 3.1 不打断主链路

权限改造不能破坏当前主业务路径：

`GitHub Issue -> 证据采集 -> Issue 详情 -> artifact 查看/下载`

权限系统必须附着在这条链路上，而不是把主链路重写一遍。

### 3.2 先做可控，再做完美

优先级顺序：

1. 先补“错误的人不能看到不该看的东西”。
2. 再补“有权限的人能申请、审批、执行高风险动作”。
3. 最后再补“企业身份源、组同步、审计检索”。

### 3.3 模型先于页面

先定义统一权限模型，再改页面。否则前端会很快演变成“菜单级隐藏”，而不是资源级控制。

### 3.4 统一授权入口

所有接口和数据查询都必须收敛到同一套 `AccessContext + Authorizer` 机制，不能继续让每个 handler 手写过滤。

## 4. 总体阶段划分

建议按 5 个阶段推进。

### 阶段 A：模型固化与代码抽象

目标：

1. 把当前“配置驱动的 viewer 过滤”重构成可扩展权限模型。
2. 引入 `role / scope / action` 三元模型。
3. 不改用户登录体验，不引入审批流。

### 阶段 B：环境与数据分级

目标：

1. 把 `prod` 和 `dev/test` 权限正式拆开。
2. 把 `summary / redacted / raw artifact` 正式拆成数据等级。
3. Issue 可见但 raw artifact 锁定的交互打通。

### 阶段 C：审批与临时授权

目标：

1. 为 `prod` 原始日志访问和高风险操作引入审批流。
2. 支持 JIT 临时授权和自动过期。
3. 让申请、审批、执行、审计形成闭环。

### 阶段 D：身份源与组同步

目标：

1. 引入 `OIDC / SSO`。
2. 支持用户组、GitHub Team、企业组同步。
3. 将 `Basic Auth` 降级为开发与应急模式。

### 阶段 E：合规与运营收口

目标：

1. 审计检索、权限审查、导出治理。
2. 角色运营、异常告警、权限漂移检查。
3. 为正式接入更多项目做治理兜底。

## 5. 横向工作流

执行时建议按 6 条横向工作流拆任务，避免只按页面或只按后端切。

### 5.1 配置与策略工作流

目标：

1. 升级配置 schema。
2. 把权限从“用户白名单”升级为“策略绑定”。

交付内容：

1. `global.security.providers`
2. `global.security.roles`
3. `global.security.subjects`
4. `global.security.groups`
5. `global.security.bindings`
6. `global.security.policies`

涉及文件：

1. [internal/config/app.go](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/internal/config/app.go)
2. [examples/config/diagbot.example.yaml](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/examples/config/diagbot.example.yaml)
3. [docs/diagbot-config-schema.md](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/docs/diagbot-config-schema.md)

### 5.2 授权引擎工作流

目标：

1. 抽象统一的 `Authorizer`。
2. 让所有 API、下载接口、列表查询都通过统一授权入口。

交付内容：

1. `Identity`
2. `AccessContext`
3. `ResourceRef`
4. `ResourceInstanceRef`
5. `OperationRef`
6. `Action`
7. `Decision`
8. `Authorizer.Can(...)`

涉及模块建议：

1. `internal/authz/`
2. `internal/api/server.go`
3. store 查询层

### 5.3 数据与持久化工作流

目标：

1. 为角色绑定、审批、审计提供持久化结构。
2. 处理从 YAML-only 到“YAML + runtime records”的过渡。

交付内容：

1. `role_bindings`
2. `approval_requests`
3. `approval_decisions`
4. `audit_events`
5. `jit_grants`

当前建议：

1. 第一阶段可以允许“bootstrap 绑定来自 YAML，运行时记录落 SQLite”。
2. 从阶段 A 开始就应明确“数据库是运行时授权真相源”。
3. YAML 只承载默认值、兼容映射和 break-glass 配置，不再作为审批、撤权、JIT 的最终依据。
4. 不要一开始就做完整权限配置后台。

### 5.4 产品与前端工作流

目标：

1. 让权限模型在界面上有正确表达。
2. 解决“看得到 Issue，但看不到 raw artifact”的 UI 断层。

交付内容：

1. 项目切换器只显示授权项目。
2. `All Issues` 只对全局角色显示。
3. raw artifact 锁定态和“申请访问”入口。
4. 审批队列视图。
5. 用户可见范围内的统计与空状态。

涉及位置：

1. [web/src/routes/+layout.svelte](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/web/src/routes/+layout.svelte)
2. [web/src/routes/issues/+page.svelte](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/web/src/routes/issues/+page.svelte)
3. [web/src/routes/issues/[org]/[repo]/[number]/+page.svelte](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/web/src/routes/issues/[org]/[repo]/[number]/+page.svelte)
4. 新的审批与访问申请页

### 5.5 审计与治理工作流

目标：

1. 先保证“有日志”。
2. 再保证“日志可查、可对账、可追责”。

交付内容：

1. 敏感读取审计。
2. 下载审计。
3. 审批审计。
4. 权限变更审计。
5. 错误拒绝原因的可观测性。

### 5.6 测试与发布工作流

目标：

1. 避免权限回归。
2. 支持灰度切换。

交付内容：

1. 权限矩阵单元测试。
2. Handler 集成测试。
3. UI 权限快照测试。
4. 配置兼容测试。
5. 发布开关与回滚策略。

## 6. 分阶段详细方案

## 阶段 A：模型固化与代码抽象

### 目标

在不改变现有登录方式的情况下，把当前 `viewer` 逻辑升级为可扩展 RBAC 骨架。

### 范围

1. 继续保留 `Basic Auth`。
2. 配置层引入 `role + scope + binding`。
3. 后端引入统一 `Authorizer`。
4. 兼容旧配置字段，避免一次性破坏样例配置。

### 核心任务

1. 在配置层新增角色与绑定 schema。
2. 设计 `Identity`, `RoleBinding`, `ResourceRef`, `Action` 类型。
3. 在中间件中将认证和授权上下文拆开。
4. 将 Issue、artifact、dashboard、approvals 的权限判断迁到统一授权入口。
5. 保留旧 `viewers` 字段，并自动映射为：
   - `allow_all -> platform_admin@workspace/*`
   - `allowed_projects -> viewer@project/{project}`
   - `allowed_repos -> viewer@repo/{org}/{repo}`
6. 定义 canonical principal 规则，例如：
   - `user:google:{sub}`
   - `user:local:{username}`
   - `group:github:{org}/{team_slug}`
7. 明确数据库与 YAML 的优先级和迁移终态。

### 交付标准

1. 当前已支持的访问控制行为不回退。
2. 新旧配置都能工作。
3. 所有 handler 不再各自维护一套权限判断。
4. 新增单元测试覆盖角色绑定和 scope 判定。

### 风险

1. 过早引入复杂 DSL 会拉高实现成本。
2. 如果不保留旧配置兼容，会直接打断现有部署。

## 阶段 B：环境与数据分级

### 目标

把“看到 Issue”与“读取 raw artifact”彻底拆开，并把 `prod` 单独纳管。

### 范围

1. 引入 `data_class`。
2. 引入环境维度 scope。
3. UI 支持锁定态。

### 核心任务

1. 在资源判断中加入：
   - `environment`
   - `data_class`
2. 将数据读取拆分成：
   - `issue_metadata.read`
   - `issue_body.read`
   - `evidence_summary.read`
   - `evidence_redacted.read`
   - `artifact_raw.download`
3. 在 scope 中补充资源实例级别：
   - `evidence/{evidence_id}`
   - `artifact/{evidence_id}`
4. 更新详情页：
   - 有权限时显示 artifact 下载
   - 无权限时显示锁定状态与申请入口
5. 定义 `404/403` 暴露策略：
   - 直接对象抓取入口默认 `404`
   - 已授权父资源上下文中的锁定态可返回 `403`
6. 更新 dashboard 和 issues 列表，确保统计只基于可见数据。

### 交付标准

1. 用户可以看到自己的 Issue，但不能越权下载原始日志。
2. `prod` 和 `test` 的 raw artifact 访问可配置为不同策略。
3. 前端不会因为权限不足展示假按钮或假入口。

### 风险

1. 如果 `issue -> evidence -> artifact` 的继承关系没抽象清楚，容易出现漏洞。
2. 如果 API 返回码不统一，前端会很难表现申请态。

## 阶段 C：审批与临时授权

### 目标

支持 `prod` 原始日志访问和高风险操作的审批闭环。

### 范围

1. 审批申请与审批决策模型。
2. JIT 授权。
3. 审批页面和申请入口。

### 核心任务

1. 建立 `approval_requests` 和 `approval_decisions` 存储。
2. 引入 `jit_grants`，包含：
   - `subject`
   - `scope`
   - `action`
   - `data_class`
   - `resource_instance`
   - `request_fingerprint`
   - `expires_at`
3. 审批对象支持：
   - 单个 `evidence/artifact` 资源实例
   - 单次诊断操作请求快照
4. 实现“申请访问 raw artifact”与“申请 prod 重新采集”两类流程。
5. 强制申请理由必填。
6. 实现“申请人与审批人不能相同”约束。
7. 对 `prod + raw artifact` 默认支持双人审批策略开关。

### 交付标准

1. 用户无法直接访问 `prod` 原始日志，但可以申请。
2. 审批通过后，用户在 TTL 内可访问对应资源。
3. 到期后权限自动回收。
4. 所有申请、审批、访问都进入审计。

### 风险

1. 若先做页面后做后端约束，容易出现审批只是“摆设”的问题。
2. 若 TTL 处理不严格，会把临时授权演变成永久授权。

## 阶段 D：身份源与组同步

### 目标

让权限绑定从“本地用户”升级到“企业身份”。

### 范围

1. `OIDC / SSO`
2. 组同步
3. 本地应急账号机制

### 核心任务

1. 增加身份 provider 抽象。
2. 支持用户组解析。
3. 支持从 GitHub Team 或企业组映射到角色绑定。
4. 保留少量 break-glass 本地账号。

### 交付标准

1. 用户登录不再依赖手工分发的 `Basic Auth`。
2. 角色主要通过组绑定，而不是逐个用户配置。
3. 本地应急账号有单独审计标签。
4. 组绑定和用户绑定都落到 canonical principal，而不是裸邮箱字符串。

### 风险

1. 身份 provider 一旦引入，就要处理 session、退出登录和 token 生命周期。
2. 如果先做 SSO 再做权限核心模型，会把复杂度放错地方。

## 阶段 E：合规与运营收口

### 目标

把权限体系从“能用”推进到“可运营、可审计、可交付”。

### 范围

1. 审计检索。
2. 权限审查。
3. 异常告警。

### 核心任务

1. 审计查询页。
2. 权限绑定审查视图。
3. JIT 和审批超时告警。
4. 高敏下载告警。
5. 周期性权限漂移检查。

### 交付标准

1. 平台管理员能解释“某人为什么能看到这份日志”。
2. 安全/审计能追溯“某人在什么时间下载了什么”。
3. 高敏访问行为可被发现和复盘。

## 7. 建议实施顺序

建议按下面顺序推进，不要跳步：

1. `A1` 配置兼容升级
2. `A2` 统一授权引擎
3. `B1` 环境与数据分级
4. `B2` 前端锁定态与申请入口
5. `C1` 审批记录和 JIT 授权
6. `C2` 审批 UI
7. `D1` 组绑定
8. `D2` OIDC/SSO
9. `E1` 审计查询与治理告警

原因：

1. 如果没有统一授权引擎，后面每增加一个角色或动作，都会导致 handler 再次散落分叉。
2. 如果没有环境与数据分级，审批流无法判断“究竟批了什么”。
3. 如果没有审批记录模型，SSO 只是换了登录方式，不会真正提升安全性。

## 8. 与当前主执行计划的对齐

建议把权限执行计划并入主计划的 `P3: 安全、审批与审计`，并细化为：

1. `done` 基础认证和项目可见性过滤 MVP。
2. `planned` 统一授权引擎重构。
3. `planned` 数据分级与 raw artifact 权限拆分。
4. `planned` `prod` 审批与 JIT 临时授权。
5. `planned` 审计视图与合规治理。
6. `planned` SSO / 组同步。

这意味着主计划里的“基础认证”已经不应再标为 `planned`，而应改为“已完成 MVP，待升级为 RBAC 骨架”。

## 9. 建议的里程碑定义

### 里程碑 M1：RBAC 骨架完成

完成标准：

1. `role + scope + action` 已进入配置和代码。
2. 旧配置可兼容。
3. 现有接口全部改走统一授权入口。

### 里程碑 M2：raw artifact 分级完成

完成标准：

1. `summary`、`redacted`、`raw` 权限分开。
2. `prod` 与 `test/dev` 行为不同。
3. UI 有明确锁定态和申请态。

### 里程碑 M3：审批闭环完成

完成标准：

1. 能申请。
2. 能审批。
3. 能临时授权。
4. 能自动失效。
5. 能审计。

### 里程碑 M4：身份源切换完成

完成标准：

1. OIDC/SSO 生效。
2. 用户组同步生效。
3. `Basic Auth` 只作为应急入口。

### 里程碑 M5：治理闭环完成

完成标准：

1. 审计可检索。
2. 高敏访问可告警。
3. 权限变更可审查。

## 10. 验收与测试要求

每个阶段都应至少具备以下验证：

1. 单元测试：
   - 角色绑定判定
   - scope 匹配
   - 环境匹配
   - data class 匹配
2. 集成测试：
   - Issue 可见但 raw artifact 不可见
   - `prod` 申请与审批
   - JIT 到期失效
3. 前端测试：
   - 菜单与项目切换器只显示授权范围
   - 锁定态 CTA 正确
   - 无权限时不泄露统计值
4. 回归测试：
   - 当前 MVP 用户仍能访问其原有范围

## 11. 一句话结论

这套权限执行方案的核心不是“补几个 if 判断”，而是把当前最小权限 MVP 升级为一套真正可扩展的：

`统一授权引擎 + 范围模型 + 数据分级 + 审批/JIT + 审计治理`

执行上应先做模型和授权骨架，再做数据分级，再做审批和身份源。这样既不会打断当前主链路，也能让 `prod` 日志访问逐步进入可控状态。
