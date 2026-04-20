# DiagBot 完整权限矩阵功能方案

## 1. 目标

这份文档定义 DiagBot 为了实现“完整权限矩阵”需要具备的功能范围、系统边界、模块拆分和推荐落地顺序。

这里的“完整权限矩阵”不是指：

1. 只有登录功能
2. 只有按项目过滤列表
3. 只有一个管理员角色

而是指一套真正能支撑多项目、多环境、敏感 artifact、审批和审计的权限系统。

目标架构应是：

`Google Workspace 认证 + DiagBot 数据库授权 + 统一 Authorizer + 审批/JIT + 审计`

## 2. 当前状态

当前代码已经具备的权限基础能力：

1. `Basic Auth`
2. Google Workspace 登录
3. 基于 `project / repo` 的可见性过滤
4. Issue、evidence、artifact、dashboard、approvals 的基础范围控制
5. 未授权详情和 artifact 返回 `404`

这些能力已经可以支撑“试点期最小权限控制”，但还不等于完整权限矩阵。

## 3. 什么叫“完整权限矩阵”

完整权限矩阵至少要覆盖下面五类问题：

1. 认证
   用户是谁。
2. 授权
   用户能看哪些项目、哪些 issue、哪些 artifact、能做哪些操作。
3. 高风险访问控制
   `prod`、`raw artifact`、重新采集、扩时间窗口、重分析如何受控。
4. 管理
   谁能给别人授权、撤权、配置审批链和项目角色。
5. 审计
   谁在什么时间看了什么、批了什么、改了什么。

少掉任何一项，都不应称为“完整权限矩阵”。

## 4. 系统边界

### 4.1 认证边界

Google Workspace 只负责认证，不负责授权。

也就是：

1. Google 负责确认登录用户的 `email / sub / hd`
2. DiagBot 自己负责决定该邮箱能访问什么资源

### 4.2 授权真相源

完整权限矩阵的授权真相源应是数据库，而不是 YAML。

YAML 只适合保留静态平台配置，例如：

1. 允许的 Workspace 域名
2. 默认审批策略
3. 默认角色定义
4. break-glass 或 bootstrap 配置

运行时授权关系应进入数据库，例如：

1. 用户
2. 项目成员关系
3. repo/env 例外授权
4. 审批单
5. JIT 临时授权
6. 审计记录

优先级必须明确：

1. 运行时判定以数据库记录为准。
2. YAML 只保留静态默认值、bootstrap 绑定、break-glass 账号和开发模式配置。
3. 当数据库与 YAML 都声明同一主体的权限时，以数据库最新状态为准。
4. 撤权、审批结果和临时授权过期必须只依赖数据库状态，不能期待通过改 YAML 生效。

## 5. 核心模块

建议把完整权限矩阵拆成 6 个模块。

### 5.1 Identity

职责：

1. 接收 Google 登录后的身份信息
2. 将 `email / sub / hd` 映射到 DiagBot 用户
3. 维护本地 session

补充要求：

1. 运行时主键应优先使用稳定主体标识，例如 `user:google:{sub}`。
2. `email` 适合作为登录别名、搜索字段和展示字段，不适合作为长期授权主键。
3. 后续 GitHub Team、Workspace Group 等组主体也应采用 canonical principal key。

### 5.2 User Store

职责：

1. 管理 DiagBot 用户
2. 记录登录状态和身份映射
3. 支持禁用用户

### 5.3 Membership / Grant Store

职责：

1. 存用户对项目的角色
2. 存 repo 和 environment 例外授权
3. 存有效期和授权来源

### 5.4 Authorizer

职责：

1. 统一判定：
   `Can(user, action, resource, scope, env, data_class, resource_instance, request_fingerprint)`
2. 替代当前散落在 handler 里的 `ViewerCanAccessIssue(...)`
3. 统一对 API、UI、下载和审批入口做控制

补充要求：

1. `resource_instance` 用于表达 `issue/evidence/artifact` 这类具体资源实例。
2. `request_fingerprint` 用于表达诊断操作本身的实际请求，例如 `source_ref`、时间窗口、目标主机和 query。
3. 高风险审批和 JIT grant 不能只绑 `project/env`，否则会出现“同 scope 下批小放大”的问题。

### 5.5 Approval / JIT

职责：

1. 高风险访问申请
2. 审批流程
3. 临时授权
4. 自动过期

补充要求：

1. 审批对象应支持绑定到 `evidence` 或 `artifact` 实例。
2. 对诊断类操作，审批对象应记录请求快照，而不是只记录“某项目 prod 操作”。
3. JIT grant 命中时应校验请求对象与审批对象一致。

### 5.6 Audit

职责：

1. 记录敏感读取
2. 记录权限变更
3. 记录审批行为
4. 支撑审计查询和追责

## 6. 功能清单

## 6.1 用户与身份

必须实现：

1. 首次 Google 登录后自动 upsert 本地用户
2. 用户状态 `active / disabled`
3. 记录最近登录时间
4. 支持禁用后立即失效

建议字段：

1. `id`
2. `email`
3. `google_subject`
4. `hosted_domain`
5. `status`
6. `last_login_at`
7. `created_at`
8. `updated_at`

建议表：

1. `users`

## 6.2 项目授权关系

这是权限矩阵的核心，不应继续放在 `viewers` YAML 里。

必须实现：

1. 用户到项目的角色绑定
2. 授权生效时间
3. 授权人记录
4. 撤权能力

建议表：

1. `project_memberships`

建议字段：

1. `id`
2. `user_id`
3. `project_key`
4. `role`
5. `granted_by`
6. `created_at`
7. `revoked_at`

## 6.3 repo / environment 例外授权

有些场景不能只按项目授权，例如：

1. 同项目下只有一个 repo 可见
2. 只允许看 `test`，不允许看 `prod`
3. 某个用户临时获得特定 repo 的例外权限

建议实现：

1. `repo_grants`
2. `env_grants`

第一版可以先不开放复杂 UI，但后端数据结构应预留。

## 6.4 角色体系

建议第一版先落 5 个角色，不要一开始做过多角色。

### `viewer`

能力：

1. 看 Issue 元数据
2. 看摘要
3. 不能看 raw artifact
4. 不能执行诊断动作

### `investigator`

能力：

1. 看脱敏 evidence
2. 可发起高敏访问申请

### `operator`

能力：

1. 可执行非 `prod` 诊断动作
2. 可请求 `prod` 相关操作

### `approver`

能力：

1. 审批高风险访问
2. 审批 `prod` 采集和高敏导出

### `platform_admin`

能力：

1. 全局配置与权限管理
2. 全局审计查看
3. 恢复和治理入口

## 6.5 资源与动作模型

完整权限矩阵的关键不是“角色名”，而是“动作如何作用在资源上”。

建议资源类型：

1. `issue`
2. `evidence_summary`
3. `evidence_redacted`
4. `artifact_raw`
5. `operation`
6. `approval`
7. `config`
8. `membership`
9. `audit_log`

建议动作：

1. `read`
2. `list`
3. `download`
4. `request`
5. `execute`
6. `approve`
7. `edit`
8. `grant`
9. `revoke`

所有 API 最终都应收敛到统一调用：

`Authorizer.Can(user, action, resource, scope, env, data_class)`

## 6.6 数据敏感级别

这是完整权限矩阵必须具备的能力。

建议 4 级：

| 级别 | 含义 |
| --- | --- |
| `L0` | issue 元数据 |
| `L1` | 摘要 |
| `L2` | 脱敏 evidence |
| `L3` | 原始 artifact |

建议默认映射：

1. `viewer -> L1`
2. `investigator -> L2`
3. `artifact_raw.download -> L3`
4. `prod + L3 -> 强制申请/审批`

## 6.7 审批与 JIT

如果没有审批与 JIT，高风险访问就只能依赖静态角色，这不足以支撑生产场景。

必须实现：

1. 请求访问 raw artifact
2. 请求 `prod` 扩大时间窗口
3. 请求 `prod` 重采集
4. 审批通过后生成短期授权
5. 授权自动过期
6. 申请理由必填
7. 审批人与申请人不能相同

建议表：

1. `approval_requests`
2. `approval_decisions`
3. `jit_grants`

## 6.8 权限管理后台

没有管理后台，权限系统就会退化成“运维直接改数据库”。

至少需要：

1. 平台管理员页
   - 用户列表
   - 项目授权
   - 撤权
2. 项目管理员页
   - 本项目成员管理
3. 审批页
   - 待审批请求
4. 审计页
   - 下载、授权、审批记录

第一版不必复杂，但必须存在正式入口。

## 6.9 审计

完整权限矩阵必须具备系统级审计。

必须记录：

1. 登录成功/失败
2. artifact 下载
3. 敏感 evidence 读取
4. 授权授予/撤销
5. 审批申请/审批结果
6. JIT grant 创建/过期

建议表：

1. `audit_events`

最小字段：

1. `actor_user_id`
2. `action`
3. `resource_type`
4. `resource_id`
5. `project_key`
6. `environment`
7. `data_class`
8. `result`
9. `reason`
10. `created_at`

## 7. 后端改造重点

完整权限矩阵落地的核心，不是只加表，而是重构权限判定入口。

建议新增模块：

```text
internal/authz/
  identity.go
  authorizer.go
  policy.go
  resource.go
```

目标：

1. 将当前 `ViewerCanAccessIssue(...)` 收敛为统一授权接口
2. 让 issue、evidence、artifact、approval、operation 都走同一套判定链
3. 避免 handler 各自维护权限逻辑

## 8. 前端必须补的能力

完整权限矩阵不仅是后端能力，也必须在 UI 上形成正确表达。

至少需要：

1. 未登录
   - 跳转 Google 登录
2. 已登录但无项目权限
   - 显示空状态
3. 可看 issue，不可看 raw artifact
   - 显示锁定卡片与申请入口
4. 待审批
   - 显示审批状态
5. 临时授权生效
   - 显示到期时间
6. 平台管理员 / 项目管理员
   - 显示成员管理入口

## 9. 推荐实现顺序

## P1：用户表与项目授权入库

目标：

1. 登录后 upsert 用户
2. 从数据库读取“这个用户能访问哪些项目”
3. 替换当前 YAML `viewers` 主路径

## P2：角色体系与统一 Authorizer

目标：

1. 引入正式角色
2. 引入统一授权判定
3. 接管 issue / evidence / artifact / dashboard / approvals

## P3：数据分级与环境隔离

目标：

1. 引入 `L0-L3`
2. 正式区分 `prod` 与 `non-prod`
3. raw artifact 锁定态打通

## P4：审批与 JIT

目标：

1. raw artifact 访问申请
2. `prod` 扩窗 / 重采集审批
3. 临时授权和自动失效

## P5：管理后台

目标：

1. 用户与项目授权管理
2. 审批页
3. 审计页

## P6：YAML 降级为 bootstrap

目标：

1. `viewers` 不再作为主权限来源
2. YAML 只保留静态平台配置和 bootstrap 能力

## 10. 不建议做的事

不建议：

1. 继续把完整授权关系写在 YAML
2. 一开始就做复杂 policy DSL
3. 用菜单隐藏代替资源级鉴权
4. 把手工 SQL 当成日常授权方式
5. 先做组织或 Group Sync 再做核心授权

## 11. 一句话结论

完整权限矩阵不是“再补几个 `allowed_projects` 字段”，而是要把 DiagBot 升级为一套真正可运营、可审计、可扩展的权限系统：

`Google 认证 + DB 授权关系 + 统一 Authorizer + 数据分级 + 审批/JIT + 审计 + 管理后台`

只有这几层都具备，DiagBot 才能安全支撑多项目、多环境和敏感 artifact 的真实生产场景。
