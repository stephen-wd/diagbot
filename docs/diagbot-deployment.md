# DiagBot 部署指南

## 1. 适用范围

这份文档面向第一次把 DiagBot 部署到测试或生产环境的工程师，覆盖：

1. 部署拓扑与前置条件
2. 配置文件与环境变量
3. Google Workspace 登录配置
4. GitHub App / webhook 接入
5. 单机部署、`systemd` 与反向代理示例
6. 数据目录、备份、升级与验收
7. 常见问题排查

当前推荐的部署形态是：

`反向代理 / TLS -> DiagBot 单个 Go 进程 -> 本地状态文件 + artifact 目录`

前端已经编译进 Go 二进制，线上不需要单独部署 Node 服务。

## 2. 部署拓扑

### 2.1 推荐拓扑

推荐使用同源单服务部署：

```text
Internet
  -> https://diagbot.example.com
  -> Nginx / Caddy / LB
  -> 127.0.0.1:8080
  -> DiagBot Go binary
     -> CONFIG_FILE
     -> DATA_FILE
     -> ARTIFACT_DIR
     -> GitHub API
     -> Google OIDC
     -> OpenAI / Ollama
     -> Loki / SSH 日志源
```

优点：

1. UI 与 API 同源，不需要额外处理浏览器跨域。
2. 构建产物只有一个 Go 二进制和一份配置。
3. Google Workspace 登录、session cookie 和 GitHub 系统链接都更简单。

### 2.2 不推荐的拓扑

不建议线上继续沿用“Vite dev server + Go API”双进程开发态。那种形态只适合本地开发。

## 3. 前置条件

### 3.1 构建机

如果在目标机直接构建，需要：

1. Go `1.25.x`
2. Node.js 与 npm
3. 可访问依赖下载源

如果在 CI 或其他机器预构建，只需要把最终二进制、配置文件和静态运行目录拷到目标机。

### 3.2 运行机

运行机至少需要：

1. Linux 或兼容的类 Unix 环境
2. 一个可写的数据目录
3. 一个可写的 artifact 目录
4. 出站网络到：
   - GitHub API
   - Google OIDC 端点
   - OpenAI 或本地 Ollama
   - 目标日志源
5. 如果使用 `ssh_file` 日志源，运行机必须安装 `ssh` 客户端

### 3.3 域名与 TLS

如果启用 Google Workspace 登录，必须为 DiagBot 配置可公开访问的 HTTPS 域名，因为：

1. Google OAuth redirect URI 需要稳定的公网地址
2. DiagBot 会根据 `PUBLIC_BASE_URL` 判断 session cookie 是否设置 `Secure`

## 4. 配置与目录规划

建议至少规划下面几个路径：

```text
/opt/diagbot/bin/diagbot
/etc/diagbot/diagbot.yaml
/etc/diagbot/diagbot.env
/var/lib/diagbot/state.db
/var/lib/diagbot/artifacts/
/var/log/diagbot/
```

说明：

1. `CONFIG_FILE` 指向 YAML 配置。
2. `DATA_FILE` 是状态存储文件。
3. `ARTIFACT_DIR` 存原始 artifact。

### 4.1 `DATA_FILE` 的格式规则

`DATA_FILE` 的后缀决定使用哪种存储实现：

1. `.db` / `.sqlite` / `.sqlite3` -> SQLite
2. 其他后缀 -> JSON 文件存储

生产环境建议使用 SQLite，例如：

```bash
DATA_FILE=/var/lib/diagbot/state.db
```

原因：

1. 更适合持续运行和增长中的状态数据
2. 避免 JSON 文件整体重写
3. 便于后续演进审批、审计与权限记录

## 5. 配置文件

主配置文件建议从 [examples/config/diagbot.example.yaml](../examples/config/diagbot.example.yaml) 复制开始。

重点检查以下内容：

1. `repos`
   GitHub 仓库、默认项目、Issue Form 映射
2. `projects`
   项目、环境、日志源绑定、审批策略
3. `log_sources`
   Loki、SSH 或其他日志源
4. `global.security`
   查看权限、Google Workspace 域限制

补充 schema 说明见 [docs/diagbot-config-schema.md](./diagbot-config-schema.md)。

## 6. 环境变量

### 6.1 必填项

最低可运行的一组环境变量：

```bash
ADDR=:8080
CONFIG_FILE=/etc/diagbot/diagbot.yaml
DATA_FILE=/var/lib/diagbot/state.db
ARTIFACT_DIR=/var/lib/diagbot/artifacts
PUBLIC_BASE_URL=https://diagbot.example.com
GITHUB_WEBHOOK_SECRET=replace-with-a-random-secret
```

### 6.2 GitHub 写回

二选一：

1. GitHub App
2. 个人或机器人 token

GitHub App 方式：

```bash
GITHUB_API_BASE_URL=https://api.github.com
GITHUB_APP_ID=123456
GITHUB_APP_PRIVATE_KEY_FILE=/etc/diagbot/github-app.pem
```

也可以用：

```bash
GITHUB_APP_PRIVATE_KEY='-----BEGIN PRIVATE KEY-----\n...'
```

Token 方式：

```bash
GITHUB_API_BASE_URL=https://api.github.com
GITHUB_TOKEN=ghp_xxx
```

### 6.3 AI 解析

如果启用了 `ai_first` 或 AI fallback，需要：

```bash
AI_BASE_URL=https://api.openai.com/v1
AI_API_KEY=sk-xxx
AI_MODEL=gpt-5.4-mini
AI_TIMEOUT_SECONDS=20
AI_IMAGE_MAX_COUNT=3
AI_IMAGE_MAX_BYTES=2097152
AI_IMAGE_FETCH_TIMEOUT_SECONDS=15
```

如果对接本地 Ollama，可将 `AI_BASE_URL` 指到本地兼容接口。

### 6.4 Loki

如果有 Loki 日志源，需要：

```bash
LOKI_BASE_URL=https://loki.example.com
LOKI_TENANT_ID=
LOKI_BEARER_TOKEN=
```

### 6.5 前端跨域

推荐线上同源部署，此时通常不需要额外设置 `FRONTEND_ORIGIN`。

只有在“UI 和 API 分域名”时才需要显式设置：

```bash
FRONTEND_ORIGIN=https://diagbot-ui.example.com
```

### 6.6 Artifact 保留

```bash
ARTIFACT_RETENTION_DAYS=7
```

行为规则：

1. 如果 `ARTIFACT_RETENTION_DAYS > 0`，优先使用环境变量。
2. 如果未设置或为 `0`，回退到 YAML 中的 `policies.retention.raw_artifact_days`。
3. 如果最终值为 `0`，自动清理关闭，由运维手工管理磁盘。

## 7. Google Workspace 登录

### 7.1 何时启用

如果你希望用户通过 Google Workspace 账号登录，而不是浏览器弹出 Basic Auth 对话框，就启用这一节。

当前实现是：

`Google OIDC 身份认证 + viewer 项目授权`

也就是：

1. Google 负责确认“这个人是谁”
2. DiagBot 的 `viewers` 负责确认“这个人能看哪些项目”
3. 认证是否启用，仍取决于 `viewers` 是否非空

### 7.2 Google Cloud Console 配置

在 Google Cloud Console 中：

1. 创建或选择项目
2. 启用 Google Identity / OAuth 相关能力
3. 创建 `OAuth 2.0 Client ID`
4. 应用类型选择 `Web application`
5. 配置 redirect URI：

```text
https://diagbot.example.com/auth/google/callback
```

### 7.3 DiagBot 配置

YAML 中配置允许的 Workspace 域：

```yaml
global:
  security:
    google_workspace:
      hosted_domains:
        - yourcompany.com
    viewers:
      - username: alice@yourcompany.com
        allowed_projects:
          - order-service
      - username: bob@yourcompany.com
        allowed_repos:
          - org: acme
            repo: payment-service
```

环境变量：

```bash
GOOGLE_OAUTH_CLIENT_ID=xxx.apps.googleusercontent.com
GOOGLE_OAUTH_CLIENT_SECRET=replace-me
AUTH_SESSION_SECRET=replace-with-a-long-random-secret
PUBLIC_BASE_URL=https://diagbot.example.com
```

建议生成 session secret：

```bash
openssl rand -hex 32
```

### 7.4 关键约束

1. `viewer.username` 必须能匹配 Google 登录用户邮箱。
2. `hosted_domains` 必须包含 Workspace 域名。
3. 即使启用了 Google Workspace，`viewers` 仍然必须配置；否则系统不会进入受控登录模式。
4. 没有 `PUBLIC_BASE_URL` 或 `AUTH_SESSION_SECRET` 时，Google 登录不会生效，服务日志会提示：
   `google workspace auth disabled: PUBLIC_BASE_URL and AUTH_SESSION_SECRET are required`
5. 开启 Google 登录后：
   - 页面访问会重定向到 `/auth/login`
   - API 未登录访问返回 `401`
   - 现有 `Basic Auth` 仍可继续用于脚本或应急访问

## 8. GitHub Webhook 配置

Webhook 地址：

```text
https://diagbot.example.com/api/v1/webhooks/github
```

Webhook secret 必须与：

```bash
GITHUB_WEBHOOK_SECRET
```

保持一致。

建议至少订阅：

1. `issues`
2. `issue_comment`
3. `installation_repositories`

## 9. 构建发布

### 9.1 本地构建

在仓库根目录执行：

```bash
make web-install
make build
```

产物：

```text
bin/diagbot
```

说明：

1. `make build` 会先构建前端，再编译 Go。
2. 生成的前端文件会写入 `internal/ui/static`，随后被 Go 二进制嵌入。
3. 运行时不需要再启动单独的前端进程。

### 9.2 推荐发布方式

推荐在 CI 或构建机上产出最终二进制，再拷贝到目标机。

这样目标机不必安装 Node.js。

## 10. `systemd` 示例

环境变量文件示例 `/etc/diagbot/diagbot.env`：

```bash
ADDR=:8080
CONFIG_FILE=/etc/diagbot/diagbot.yaml
DATA_FILE=/var/lib/diagbot/state.db
ARTIFACT_DIR=/var/lib/diagbot/artifacts
PUBLIC_BASE_URL=https://diagbot.example.com
GITHUB_WEBHOOK_SECRET=replace-me
GITHUB_APP_ID=123456
GITHUB_APP_PRIVATE_KEY_FILE=/etc/diagbot/github-app.pem
GOOGLE_OAUTH_CLIENT_ID=xxx.apps.googleusercontent.com
GOOGLE_OAUTH_CLIENT_SECRET=replace-me
AUTH_SESSION_SECRET=replace-me
AI_BASE_URL=https://api.openai.com/v1
AI_API_KEY=replace-me
AI_MODEL=gpt-5.4-mini
```

服务文件示例 `/etc/systemd/system/diagbot.service`：

```ini
[Unit]
Description=DiagBot API
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=diagbot
Group=diagbot
WorkingDirectory=/opt/diagbot
EnvironmentFile=/etc/diagbot/diagbot.env
ExecStart=/opt/diagbot/bin/diagbot
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full
ProtectHome=true
ReadWritePaths=/var/lib/diagbot /var/log/diagbot
StandardOutput=append:/var/log/diagbot/stdout.log
StandardError=append:/var/log/diagbot/stderr.log

[Install]
WantedBy=multi-user.target
```

启用：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now diagbot
sudo systemctl status diagbot
```

## 11. 反向代理示例

### 11.1 Nginx

```nginx
server {
    listen 80;
    server_name diagbot.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl http2;
    server_name diagbot.example.com;

    ssl_certificate     /etc/letsencrypt/live/diagbot.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/diagbot.example.com/privkey.pem;

    client_max_body_size 10m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Host $host;
    }
}
```

说明：

1. Google Workspace 登录建议始终走 HTTPS。
2. webhook 入口也建议复用同一个公网域名。

## 12. 目录初始化与权限

推荐：

```bash
sudo useradd --system --home /opt/diagbot --shell /usr/sbin/nologin diagbot
sudo mkdir -p /opt/diagbot/bin /etc/diagbot /var/lib/diagbot/artifacts /var/log/diagbot
sudo chown -R diagbot:diagbot /opt/diagbot /var/lib/diagbot /var/log/diagbot
sudo chmod 750 /etc/diagbot
```

敏感文件建议：

1. `github-app.pem` 仅 root 和服务用户可读
2. `diagbot.env` 仅 root 和服务用户可读

## 13. 首次上线检查

### 13.1 健康检查

```bash
curl -si https://diagbot.example.com/api/v1/healthz
```

预期：

```http
HTTP/1.1 200 OK
```

### 13.2 登录检查

如果启用了 Google Workspace：

1. 打开 `https://diagbot.example.com/issues`
2. 浏览器应跳转到 Google 登录
3. 登录后返回 `/issues`

### 13.3 权限检查

1. 使用一个只授权 `order-service` 的账号登录
2. 在 `/issues` 中只能看到该项目的 issue
3. 访问其他项目 issue 详情应失败

### 13.4 Webhook 检查

创建一个测试 Issue 或测试评论后，确认：

1. DiagBot 收到 webhook
2. Issue 在系统页可见
3. 如果配置了 GitHub 写回，Issue 上能看到摘要评论或状态标签

### 13.5 Artifact 检查

对一个可触发采集的测试 Issue，确认：

1. `ARTIFACT_DIR` 下生成文件
2. UI 能打开对应 Issue 详情
3. artifact 下载链接可用

## 14. 备份与恢复

至少备份以下内容：

1. `CONFIG_FILE`
2. `DATA_FILE`
3. `ARTIFACT_DIR`
4. GitHub App 私钥
5. `diagbot.env`

恢复时优先顺序：

1. 恢复配置与密钥
2. 恢复 `DATA_FILE`
3. 恢复 `ARTIFACT_DIR`
4. 启动二进制

## 15. 升级流程

推荐步骤：

1. 备份 `DATA_FILE` 与 `ARTIFACT_DIR`
2. 备份 `CONFIG_FILE`
3. 上传新二进制
4. 如有配置变更，更新 `diagbot.yaml` 与 `diagbot.env`
5. 重启服务
6. 执行健康检查与 smoke test

示例：

```bash
sudo systemctl stop diagbot
sudo cp /var/lib/diagbot/state.db /var/lib/diagbot/state.db.bak.$(date +%F-%H%M%S)
sudo cp /opt/diagbot/bin/diagbot /opt/diagbot/bin/diagbot.bak.$(date +%F-%H%M%S)
sudo install -m 755 ./bin/diagbot /opt/diagbot/bin/diagbot
sudo systemctl start diagbot
sudo systemctl status diagbot
```

## 16. 常见问题排查

### 16.1 页面持续跳转到登录

检查：

1. `GOOGLE_OAUTH_CLIENT_ID`
2. `GOOGLE_OAUTH_CLIENT_SECRET`
3. `AUTH_SESSION_SECRET`
4. `PUBLIC_BASE_URL`
5. Google Cloud Console 中的 redirect URI 是否完全一致

### 16.2 Google 登录成功但提示无权限

说明：

1. Google 只负责认证
2. DiagBot 仍需要 `viewers` 里有对应邮箱

检查：

1. `viewers.username` 是否是用户邮箱
2. `allowed_projects` 或 `allowed_repos` 是否正确
3. `google_workspace.hosted_domains` 是否包含该域

### 16.3 GitHub 评论里没有系统链接

通常是：

1. `PUBLIC_BASE_URL` 未设置
2. GitHub 写回凭据未配置

### 16.4 Webhook 返回签名错误

检查：

1. GitHub webhook secret
2. `GITHUB_WEBHOOK_SECRET`

### 16.5 `ssh_file` 采集失败

检查：

1. 运行机是否有 `ssh`
2. 目标主机、防火墙、堡垒机是否可达
3. SSH key 和只读账号是否正确
4. `allowed_commands` 是否过严导致命令被安全策略阻断

### 16.6 artifact 很快消失

检查：

1. `ARTIFACT_RETENTION_DAYS`
2. `policies.retention.raw_artifact_days`

### 16.7 UI 打开正常，但 API 请求是 `401`

如果使用的是独立前端域名，检查：

1. `FRONTEND_ORIGIN`
2. 浏览器是否带上 cookie
3. 反向代理是否错误剥离了 cookie 或 `Host`

## 17. 建议的上线顺序

推荐顺序：

1. 先在测试环境部署同源单服务
2. 先用 `Basic Auth + viewer` 验证项目可见性
3. 再接 Google Workspace 登录
4. 再接 GitHub App 写回
5. 最后接真实 `prod` 日志源与审批策略

这样能把“认证问题”“GitHub 配置问题”“日志采集问题”拆开定位，而不是第一次上线就全部耦合在一起。
