# DiagBot 多仓库配置与数据模型

## 1. 目标

这份文档回答两个落地问题：

1. 多仓库模式下，DiagBot 的配置中心应该长什么样。
2. 后端数据库应该怎样建表，才能支撑幂等、审计、回写和后续扩展。

假设前提：

1. GitHub Issue 分散在各项目仓库中。
2. 一个组织级 GitHub App 安装到多个仓库。
3. 不同仓库可能映射到不同项目、不同环境、不同日志源。
4. `prod` 与 `dev/test` 的权限策略不同。

## 2. 配置设计原则

### 2.1 分层

配置建议分成四层：

1. `global`
   GitHub App、对象存储、审计、全局标签命名。
2. `repos`
   每个 `org/repo` 的 issue 入口、字段别名、允许的命令、默认项目。
3. `projects`
   业务项目、环境、日志路由、审批要求。
4. `policies`
   脱敏、工件保留、LLM 使用、审批和 RBAC。

### 2.2 可热更新

不要把项目路由和日志源写死在代码里。实际运维中最容易变化的是：

1. 仓库和项目映射
2. 新增或迁移日志源
3. 服务器列表
4. `prod` 审批策略
5. 标签和 Issue Form 的 heading 别名

### 2.3 配置即契约

后端不应假设所有仓库用完全相同的模板展示文案。

真正需要稳定的是：

1. 规范化后的字段名
2. repo 对字段 heading 的别名映射
3. repo 到 project 的映射规则

## 3. 推荐配置文件布局

如果第一版先用 Git 管理配置，建议目录如下：

```text
config/
  diagbot.yaml
  repos/
    org-repo-a.yaml
    org-repo-b.yaml
  projects/
    order-service.yaml
    payment-service.yaml
  policies/
    redaction.yaml
    approvals.yaml
```

如果后续改成数据库配置中心，上述结构仍然可以作为导入导出的 canonical format。

## 4. 顶层 YAML Schema

推荐的顶层结构：

```yaml
version: 1

global:
  github:
    app_id: 123456
    webhook:
      expected_events:
        - issues
        - issue_comment
        - installation_repositories
    labels:
      pending: "diag/pending"
      needs_info: "diag/needs-info"
      collecting: "diag/collecting"
      analyzed: "diag/analyzed"
      manual_review: "diag/manual-review"
      failed: "diag/failed"
    bot_comment_marker: "<!-- diagbot:summary-comment -->"

  artifact_store:
    provider: s3
    bucket: diagbot-artifacts
    url_ttl_seconds: 86400

  llm:
    enabled: true
    allow_prod: false
    redact_before_send: true

  parsing:
    mode: rule_first
    ai_fallback_enabled: true
    ai_confidence_threshold: 0.80
    max_lookback_days: 7
    allow_ai_to_decide_prod_collection: false

  security:
    audit_log_enabled: true
    google_workspace:
      hosted_domains:
        - example.com
    roles:
      - name: platform-admin
        actions:
          - "*"
        scopes:
          - all: true
      - name: order-project-reader
        actions:
          - issue.read
          - run.read
          - approval.read
          - evidence.read
          - artifact.read
          - diagnostic.run
        scopes:
          - projects:
              - order-service
    bindings:
      - name: admin-binding
        subjects:
          - admin
        roles:
          - platform-admin
      - name: order-reader-binding
        subjects:
          - engineer@example.com
        roles:
          - order-project-reader
    viewers:
      - username: admin
        password_env: DIAGBOT_ADMIN_PASSWORD
        allow_all: true
      - username: engineer@example.com
        allowed_projects:
          - order-service

`roles` and `bindings` are the preferred permission-matrix inputs. `viewers`
remain supported for authentication and backward compatibility; existing
`allow_all`, `allowed_projects`, and `allowed_repos` entries are mapped into the
same authorization engine automatically.

repos:
  - org: acme
    repo: order-service
    enabled: true
    installation_required: true
    default_project: order-service
    parser_contract: v1
    issue_form:
      accepted_titles:
        - "[diag]"
      field_aliases:
        project:
          - "Project"
          - "Service"
        environment:
          - "Environment"
          - "Env"
        time_range:
          - "Time Range"
          - "Incident Window"
        identifier_type:
          - "Identifier Type"
        identifier_value:
          - "Identifier Value"
          - "Trace ID / Request ID / User ID"
        symptom:
          - "Symptom"
          - "Problem Description"
        severity:
          - "Severity"
    commands:
      enabled:
        - rerun
        - status
        - summarize
    labels:
      pending: "diag/pending"
      needs_info: "diag/needs-info"
      collecting: "diag/collecting"
      analyzed: "diag/analyzed"
      manual_review: "diag/manual-review"
      failed: "diag/failed"
    authorization:
      prod_allowed_teams:
        - sre
        - team-order-leads

projects:
  - key: order-service
    display_name: Order Service
    owners:
      - team-order
    repo_bindings:
      - org: acme
        repo: order-service
        mode: primary
    environments:
      dev:
        source_ref: loki-order-dev
        approval_policy: auto
      test:
        source_ref: loki-order-test
        approval_policy: auto
      prod:
        source_ref: loki-order-prod
        approval_policy: team-approval
        llm_allowed: false

log_sources:
  - ref: loki-order-dev
    type: loki
    selector_template: '{service_name="order-service",deployment_environment_name="dev"}'
    timeout_seconds: 20
    max_lines: 2000
    max_bytes: 5242880

  - ref: loki-order-prod
    type: loki
    selector_template: '{service_name="order-service",deployment_environment_name="prod"}'
    timeout_seconds: 15
    max_lines: 1000
    max_bytes: 2097152

  - ref: test-order-ssh
    type: ssh_file
    bastion_ref: bastion-main
    hosts:
      - test-app-01
      - test-app-02
    file_patterns:
      - /data/logs/order-service/app.log
      - /data/logs/order-service/app.log.1
    max_hosts_per_run: 2
    max_bytes: 10485760

policies:
  redaction:
    rules:
      - kind: regex
        name: bearer_token
        pattern: '(?i)bearer\\s+[a-z0-9._-]+'
        replacement: 'Bearer [REDACTED]'
      - kind: regex
        name: email
        pattern: '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}'
        replacement: '[REDACTED_EMAIL]'

  retention:
    raw_artifact_days: 7
    redacted_artifact_days: 30
    analysis_days: 180
```

Google Workspace 登录所需的敏感配置不建议放进 YAML，而应通过运行时环境变量提供：

1. `GOOGLE_OAUTH_CLIENT_ID`
2. `GOOGLE_OAUTH_CLIENT_SECRET`
3. `AUTH_SESSION_SECRET`
4. `PUBLIC_BASE_URL`

其中：

1. `GOOGLE_OAUTH_CLIENT_ID` 和 `GOOGLE_OAUTH_CLIENT_SECRET` 用于 OAuth 2.0 web application。
2. `AUTH_SESSION_SECRET` 用于签名登录后的 session cookie。
3. `PUBLIC_BASE_URL` 必须是用户实际访问 DiagBot 的外网地址，Google Cloud Console 里的 redirect URI 应配置为：
   `https://your-diagbot-host/auth/google/callback`

## 5. Repo 级配置要点

### 5.1 为什么必须有 `field_aliases`

GitHub Issue Form 的 YAML 里有 `id`，但提交后 issue 内容会变成 markdown。GitHub 官方文档明确说明，用户提交的响应会被转换成 issue body markdown，而且提交后用户仍可编辑。  
这意味着后端不能只依赖 `id`，必须能从 markdown 标题文本反推字段。  
文档：<https://docs.github.com/communities/using-templates-to-encourage-useful-issues-and-pull-requests/syntax-for-issue-forms>

因此建议：

1. 每个仓库定义 heading 别名映射。
2. 解析时先按 heading 映射字段。
3. heading 不匹配时再做兜底正则。
4. 规则解析失败后，才允许进入 AI fallback。

### 5.2 `default_project`

如果一个仓库只对应一个项目，建议配置 `default_project`，这样 Issue Form 里可以不再单独询问项目名。

如果一个仓库映射多个服务，再保留 `project` 字段。

### 5.3 `commands`

第一版只建议开放：

1. `status`
2. `rerun`
3. `summarize`

不要一开始开放自由文本指令，否则权限和误触发会很快失控。

## 6. 日志源抽象

后端不要直接写“如果是某某项目就调 Loki，否则 SSH”这种硬编码逻辑。

统一接口建议：

```go
type LogSource interface {
    Query(ctx context.Context, req QueryRequest) (QueryResult, error)
}
```

最少支持三类：

1. `loki`
2. `elastic`
3. `ssh_file`

统一请求结构：

```json
{
  "project": "order-service",
  "environment": "prod",
  "time_start": "2026-04-17T10:20:00+07:00",
  "time_end": "2026-04-17T10:35:00+07:00",
  "identifiers": {
    "trace_id": "abc123",
    "request_id": null,
    "user_id": null
  },
  "keywords": ["timeout", "panic", "exception"]
}
```

## 7. 推荐数据库模型

数据库以 PostgreSQL 为例。

### 7.1 `github_installation`

记录 GitHub App 安装信息。

```sql
create table github_installation (
  id bigserial primary key,
  installation_id bigint not null unique,
  account_login text not null,
  account_type text not null,
  target_type text not null,
  suspended_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
```

### 7.2 `repo_binding`

记录 repo 基本信息及其配置快照。

```sql
create table repo_binding (
  id bigserial primary key,
  installation_id bigint not null references github_installation(installation_id),
  org_name text not null,
  repo_name text not null,
  full_name text not null unique,
  enabled boolean not null default true,
  default_project text,
  parser_contract text not null default 'v1',
  labels_json jsonb not null default '{}'::jsonb,
  field_aliases_json jsonb not null default '{}'::jsonb,
  commands_json jsonb not null default '{}'::jsonb,
  authorization_json jsonb not null default '{}'::jsonb,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

create index repo_binding_installation_idx on repo_binding(installation_id);
create index repo_binding_org_repo_idx on repo_binding(org_name, repo_name);
```

### 7.3 `project_environment`

记录项目和环境到日志源的路由。

```sql
create table project_environment (
  id bigserial primary key,
  project_key text not null,
  environment text not null,
  source_ref text not null,
  approval_policy text not null,
  llm_allowed boolean not null default false,
  enabled boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique(project_key, environment)
);
```

### 7.4 `log_source`

记录日志源配置。

```sql
create table log_source (
  id bigserial primary key,
  source_ref text not null unique,
  source_type text not null,
  source_config_json jsonb not null,
  enabled boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);
```

### 7.5 `webhook_delivery`

用于 webhook 幂等和审计。

```sql
create table webhook_delivery (
  id bigserial primary key,
  delivery_id text not null unique,
  event_name text not null,
  action text,
  installation_id bigint,
  org_name text,
  repo_name text,
  issue_number bigint,
  sender_login text,
  received_at timestamptz not null default now(),
  processed_at timestamptz,
  status text not null default 'received',
  error_message text,
  payload_json jsonb not null
);

create index webhook_delivery_lookup_idx
  on webhook_delivery(event_name, org_name, repo_name, issue_number);
```

### 7.6 `diag_issue`

Issue 的规范化上下文。

```sql
create table diag_issue (
  id bigserial primary key,
  github_issue_id bigint not null unique,
  issue_node_id text,
  org_name text not null,
  repo_name text not null,
  issue_number bigint not null,
  installation_id bigint,
  project_key text,
  environment text,
  severity text,
  symptom text,
  time_start timestamptz,
  time_end timestamptz,
  identifier_type text,
  identifier_value text,
  normalized_fields_json jsonb not null default '{}'::jsonb,
  parse_status text not null default 'pending',
  current_state text not null default 'pending',
  bot_comment_id bigint,
  opened_by text,
  updated_by text,
  closed_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique(org_name, repo_name, issue_number)
);

create index diag_issue_lookup_idx
  on diag_issue(org_name, repo_name, issue_number);

create index diag_issue_state_idx
  on diag_issue(current_state, project_key, environment);
```

### 7.7 `diag_run`

每次诊断执行一条 run。

```sql
create table diag_run (
  id bigserial primary key,
  diag_issue_id bigint not null references diag_issue(id),
  trigger_type text not null,
  trigger_source text not null,
  requested_by text,
  run_status text not null default 'queued',
  approval_status text not null default 'not_required',
  start_reason text,
  end_reason text,
  approved_by text,
  started_at timestamptz,
  finished_at timestamptz,
  created_at timestamptz not null default now()
);

create index diag_run_issue_idx on diag_run(diag_issue_id, created_at desc);
create index diag_run_status_idx on diag_run(run_status, created_at);
```

### 7.8 `diag_evidence`

记录每条证据来源和摘要。

```sql
create table diag_evidence (
  id bigserial primary key,
  diag_run_id bigint not null references diag_run(id),
  evidence_type text not null,
  source_ref text not null,
  host text,
  stream_ref text,
  file_path text,
  query_expr text,
  line_count integer,
  byte_count bigint,
  snippet_text text,
  snippet_sha256 text,
  redacted boolean not null default false,
  created_at timestamptz not null default now()
);

create index diag_evidence_run_idx on diag_evidence(diag_run_id);
create index diag_evidence_source_idx on diag_evidence(source_ref, host);
```

### 7.9 `diag_artifact`

记录原始和脱敏工件。

```sql
create table diag_artifact (
  id bigserial primary key,
  diag_run_id bigint not null references diag_run(id),
  artifact_kind text not null,
  storage_key text not null,
  content_type text not null,
  size_bytes bigint not null,
  redacted boolean not null default false,
  retention_until timestamptz,
  created_at timestamptz not null default now()
);

create index diag_artifact_run_idx on diag_artifact(diag_run_id);
```

### 7.10 `diag_analysis`

记录规则分析和 LLM 摘要。

```sql
create table diag_analysis (
  id bigserial primary key,
  diag_run_id bigint not null references diag_run(id),
  analysis_type text not null,
  model_name text,
  confidence text,
  facts_json jsonb not null default '[]'::jsonb,
  hypotheses_json jsonb not null default '[]'::jsonb,
  recommendations_json jsonb not null default '[]'::jsonb,
  raw_output text,
  created_at timestamptz not null default now()
);

create index diag_analysis_run_idx on diag_analysis(diag_run_id);
```

### 7.11 `diag_approval`

记录审批流程，主要用于 `prod`。

```sql
create table diag_approval (
  id bigserial primary key,
  diag_run_id bigint not null references diag_run(id),
  approval_kind text not null,
  requested_from text not null,
  requested_by text not null,
  status text not null default 'pending',
  decided_by text,
  decided_at timestamptz,
  note text,
  created_at timestamptz not null default now()
);

create index diag_approval_run_idx on diag_approval(diag_run_id);
create index diag_approval_status_idx on diag_approval(status, created_at);
```

## 8. 关键状态机

### 8.1 Issue 状态

推荐统一成以下状态：

1. `pending`
   刚收到 issue，尚未完成解析。
2. `needs_info`
   字段不足，等待补充。
3. `awaiting_approval`
   可解析，但高权限抓取前要审批。
4. `collecting`
   正在采集日志。
5. `analyzing`
   正在分析。
6. `analyzed`
   已输出摘要。
7. `manual_review`
   自动流程不够确定，需要人工。
8. `failed`
   采集或分析失败。
9. `closed`
   issue 已关闭。

### 8.2 Run 状态

1. `queued`
2. `blocked`
3. `running`
4. `succeeded`
5. `failed`
6. `canceled`

## 9. 幂等和去重策略

### 9.1 Webhook 幂等

GitHub 官方文档要求 webhook 接收端做签名校验，且在高流量生产场景下建议采用异步处理。  
文档：<https://docs.github.com/apps/creating-github-apps/registering-a-github-app/using-webhooks-with-github-apps>  
签名校验：<https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries>

做法：

1. 使用 `X-GitHub-Delivery` 作为 webhook 幂等键。
2. 原始 payload 先入 `webhook_delivery`。
3. 同一个 delivery_id 第二次到达时直接忽略。

### 9.2 Run 去重

常见重复触发场景：

1. issue `opened` 后马上被 `edited`
2. 同一个用户重复发送 `/diag rerun`
3. webhook 重投递

推荐规则：

1. 同一个 issue 在 60 秒内只允许一个 `queued/running` 的同类 run。
2. 如果新事件只是补 label，不重新触发。
3. `issue_comment.created` 只有匹配命令才触发新 run。

## 10. 审计字段最低要求

最低必须能回答：

1. 哪个 GitHub 用户触发了什么动作
2. 作用于哪个 `org/repo#issue`
3. 查了哪些日志源
4. 取了多少数据
5. 哪些工件脱敏了
6. 哪一条 GitHub comment 被创建或更新

## 11. 第一版最小落地集

如果要尽快上线，第一版最少落下面这些表：

1. `github_installation`
2. `repo_binding`
3. `webhook_delivery`
4. `diag_issue`
5. `diag_run`
6. `diag_evidence`
7. `diag_analysis`

审批和工件表可以第二阶段再补。

## 12. 建议的第一版配置约束

1. 每个试点仓库只映射一个默认项目。
2. 先只支持 `dev/test/prod` 三个环境值。
3. 先只支持一种主日志源，例如 Loki。
4. `ssh_file` 只作为少数项目兜底。
5. 先不支持仓库级自由扩展字段。

这样可以把 parser、路由和回写先稳定住。

## 13. 相关官方资料

1. GitHub App 安装并选择仓库：<https://docs.github.com/developers/apps/managing-github-apps/installing-github-apps>
2. GitHub App Webhook：<https://docs.github.com/apps/creating-github-apps/registering-a-github-app/using-webhooks-with-github-apps>
3. Webhook 签名校验：<https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries>
4. Issue Forms 语法与约束：<https://docs.github.com/communities/using-templates-to-encourage-useful-issues-and-pull-requests/syntax-for-issue-forms>
