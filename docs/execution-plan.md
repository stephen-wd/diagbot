# DiagBot 执行计划与进度

## 状态定义

- `done`：已完成并进入当前代码
- `in_progress`：正在开发
- `planned`：已确认方向，但尚未开始
- `blocked`：依赖外部条件，暂时无法推进

## 当前产品主线

当前执行计划必须围绕下面这条主线推进：

`GitHub Issue -> AI 解析 -> 判断是否需要诊断 -> 证据快照 -> artifact 保存 -> 系统页展示 -> GitHub 回写摘要和系统链接`

这意味着优先级已经从”精准检索几行日志”调整为：

1. DiagBot 是自动化 issue 分析与证据搜集服务，不是研发的排查工作区
2. 先保全证据
3. 再做摘要分析
4. GitHub 作为入口和通知层
5. DiagBot 系统页是结果查看页，供研发消费 DiagBot 的输出
6. 审批用于查看、下载、扩采等高风险动作，而不是阻塞首轮证据保全

## 当前完成情况

截至当前代码，已经具备的能力：

1. `done` Go 单服务骨架与 `go:embed` 前端部署
2. `done` SvelteKit CSR 管理后台骨架
3. `done` `Makefile`、本地开发和构建链路
4. `done` YAML 配置加载
5. `done` GitHub webhook 接收、签名校验和 delivery 去重
6. `done` GitHub App installation token 与基础 comment/label 回写
7. `done` repo 感知的 issue 解析链路
8. `done` AI parser 接线，支持 `ai_first`
9. `done` issue 正文、结构化评论、图片共同进入解析上下文
10. `done` 非诊断 issue 跳过逻辑
11. `done` 缺环境等关键信息时的追问逻辑
12. `done` issue 普通评论会触发重新解析并继续推进状态
13. `done` `ssh_file` 日志源模型与远程命令执行
14. `done` 自定义 SSH 端口支持
15. `done` evidence 本地持久化
16. `done` artifact 本地落盘与下载接口
17. `done` 一个 issue 对应多份 evidence 的数据模型
18. `done` issue 详情 API
19. `done` issue 详情 UI，支持查看 evidence 和 artifact 链接
20. `done` GitHub 汇总评论可带系统页链接
21. `done` `dry-run` 只分析不回填的安全验证接口

## 当前仍未完成的关键能力

### P0: 真实试点 + 证据保全主链路

P0 不再只是能力堆叠，而是”让一个真实仓库跑起来 1–2 周”。所有 snapshot 策略、时间窗口、评论格式的决策，在没有真实试点打脸之前都是纸面设计。

1. `planned` 真实 GitHub App 试点仓库联调
   选择一个内部低风险仓库，完整跑通 `issue -> 解析 -> 快照 -> artifact -> 系统页 -> 评论回写` 闭环。此项**先于**下面的 snapshot 增强。
   试点 issue 来源应同时包含：
   - 研发自己提的线上 / 回归问题
   - QA 在验收测试中提的异常（测试环境场景）
   - 产品在验收中提的疑问
   目的是验证解析和采集对多来源 issue 都能稳定工作，而不是验证三类用户都能用系统页。

2. `planned` MVP 基线度量采集
   在试点仓库上线前记录以下基线，上线后作为对比依据：
   - issue 打开到拿到日志的 P50 / P90 耗时（研发视角）
   - 平均 SSH 主机数、手工下载日志文件数
   - 过去 3 个月 “想查日志时已 rotate” 事件数
   - 研发被 QA / 产品 at “帮我看一下后端日志” 的次数
   详见 PRD §3.2。

3. `in_progress` snapshot-first 采集策略
   当前 `diagnostics/query` 仍然偏”查询式”，下一步要改成”先抓宽时间窗口快照，再从快照里筛重点”。默认参数按 PRD §7.4 表格配置化。
   - `done` 空 `TimeRangeRaw` 时改为围绕 issue `createdAt` 的对称窗口；`prod` ±15min，其他环境 ±30min（`DefaultSnapshotWindow`）。
   - `planned` `max_hosts / max_paths_per_host / max_bytes_per_artifact / allow_rotated` 等其余 §7.4 参数配置化。

4. `planned` rotated 文件采集
   当前只抓当前文件，后续需要支持 `.1`、压缩历史文件或项目定义的轮转模式。

5. `planned` 多主机、多路径、多窗口的 evidence 聚合策略
   当前已有多份 evidence 模型，但快照编排仍需增强。

6. `planned` rerun / resnapshot 的完整状态机
   当前 issue/run 流程可用，但还不是完整的证据采集任务状态机。

### P1: 存储保留 + 失败降级

这两项是 MVP 的隐性前置条件，不能 punt 到”工程化阶段”。

1. `in_progress` artifact 保留与清理策略
   按 PRD §15 实现：单 artifact / 单 issue / 系统级磁盘水位三层上限；issue 关闭后的默认 TTL；`truncated=true` 元数据。
   - `done` 按 mtime 的全局 TTL 清理（`artifacts.Store.PurgeOlderThan`），从 `ARTIFACT_RETENTION_DAYS` 或 `policies.retention.raw_artifact_days` 读取，每日触发一次。
   - `planned` 单 artifact / 单 issue 字节上限，以及按 `status=closed` 区分 30 天 / 90 天 TTL。
   - `planned` 系统级磁盘水位告警（80% 拒新，90% 拒所有）。
   - `planned` `truncated=true` 元数据。

2. `planned` 采集依赖降级路径
   按 PRD §16 实现：SSH 部分主机失败不阻塞其他主机；AI 不可用自动回退纯规则；GitHub 回写失败异步重试；webhook delivery 对账扫描。

3. `planned` 单 artifact / 单 issue 去重
   同一 `project + env + host + log_path + time_window` 的重复采集复用已有 artifact。

### P2: GitHub 与系统页闭环

1. `in_progress` GitHub 汇总评论增强
   当前已能写系统页链接，下一步要写 evidence 数量、最新摘要、最新 artifact 概况。

2. `planned` issue 系统页的操作入口
   例如 rerun、扩时间窗口、重新分析、审批。

### P3: 安全、审批与审计（`prod` 上线前置）

第一阶段不要求复杂权限矩阵，但以下四项是 `prod` 接入前的硬门槛：

1. `done` 管理后台基础认证与项目可见性过滤 MVP
   已完成 `Basic Auth + allowed_projects / allowed_repos`，Issue 列表、Issue 详情、artifact 下载、dashboard、approvals 已接入范围过滤；未授权详情与 artifact 返回 `404`。
2. `planned` 统一授权引擎重构
   将当前基于 `viewer` 的过滤升级为 `role + scope + action` 模型，收敛为统一 `Authorizer`，避免 handler 各自拼权限判断。
3. `planned` 日志脱敏与数据分级
4. `planned` artifact 下载访问控制增强
   在现有可见性基础上，补齐 `environment + data_class` 维度，特别是 `prod` raw artifact 的独立授权。
5. `planned` `prod` 审批策略配置化（结合 PRD §7.4 的受限快照默认值）
6. `planned` JIT 临时授权与审批链路
7. `planned` 审计视图和错误排障视图
8. `planned` 企业身份源与组同步

补充文档：

1. 权限矩阵设计见 [docs/diagbot-permission-matrix-design.md](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/docs/diagbot-permission-matrix-design.md)
2. 执行方案见 [docs/diagbot-permission-execution-plan.md](/Volumes/Projects26/go/src/git.y9i.net/tools/diagbot/docs/diagbot-permission-execution-plan.md)

### P4: AI 质量提升

1. `in_progress` AI 解析稳定性优化
   继续提升对环境、issue 类型、业务标识的提取稳定性；需要兼容 QA / 产品视角的非技术文案。

2. `planned` AI 摘要层
   MVP 用模板摘要支撑闭环（详见 PRD §11.1），本阶段引入 AI 摘要提升研发阅读效率；AI 不可用时自动回退到模板摘要。

3. `planned` 历史案例和 runbook 检索
4. `planned` 识别业务 ID、错误码后用于证据摘要，而不是直接决定是否采集

### P5: 工程化与交付

1. `planned` CI
2. `planned` 发布流程或容器化
3. `planned` 监控与指标（结合 PRD §3.2 的业务度量基线持续观测）

## 分阶段执行计划

## 阶段 1: 打通 Issue -> 结果页

目标：

1. GitHub issue 能进入 DiagBot
2. issue 能被解析成系统内上下文
3. DiagBot 系统页能作为结果查看页展示分析与证据

当前状态：

1. `done` webhook 接收与去重
2. `done` issue / comment 解析
3. `done` issue 详情 API / UI
4. `done` 系统页链接回写基础能力

完成标准：

1. 一个真实 GitHub issue 可以在系统里打开对应的结果页
2. GitHub 评论里能看到系统页链接

## 阶段 2: 打通证据快照主链路

目标：

1. issue 被识别为运行故障后，优先抓取日志快照
2. 一次 issue 可以积累多份 evidence
3. 原始 artifact 可在系统内查看或下载

当前状态：

1. `done` `ssh_file` 基础适配器
2. `done` artifact 本地落盘
3. `done` evidence 下载接口
4. `in_progress` snapshot-first 编排

剩余任务：

1. `planned` 按默认时间窗口抓取快照而不是只依赖 query
2. `planned` 支持 rotated 文件
3. `planned` 支持多主机并发采集后的 evidence 聚合
4. `planned` 支持 resnapshot / rerun

完成标准：

1. 对真实测试 issue，能在系统里看到多份 evidence
2. 每份 evidence 都能对应 artifact

## 阶段 3: GitHub 摘要与状态回写

目标：

1. GitHub 上能看到当前状态
2. GitHub 上能快速跳回系统页
3. GitHub 评论不承载原始日志，只承载摘要和链接

当前状态：

1. `done` comment/label 基础回写
2. `done` 系统页链接回写基础能力
3. `planned` evidence 摘要增强

完成标准：

1. GitHub issue 上能看到：
   - 状态
   - 已保全证据数量
   - 最新摘要
   - 系统链接

## 阶段 4: 安全与治理（`prod` 上线前置）

目标：

1. `prod` 诊断边界清晰
2. artifact 和 GitHub 输出都可控
3. 任何在 prod 环境持久化日志的部署都先完成基础认证

任务：

1. `done` 管理后台基础认证与项目级可见性过滤 MVP
2. `planned` 统一授权引擎与 RBAC 骨架
3. `planned` 脱敏规则与数据分级
4. `planned` artifact 访问控制增强
5. `planned` 审批策略配置化（按 PRD §7.4 默认值）
6. `planned` JIT 临时授权
7. `planned` 审计与错误视图
8. `planned` 身份源与组同步

完成标准：

1. GitHub 上只出现可公开摘要
2. 原始 artifact 只在系统内受控访问
3. `prod` 首轮快照不会因为审批延迟而错过证据窗口
4. 管理后台不再允许匿名访问
5. 用户只能看到自己范围内的项目与 Issue
6. `prod` raw artifact 访问具备审批、时效和审计边界

## 阶段 5: AI 与知识增强

目标：

1. AI 解析更稳
2. AI 摘要更有用
3. 系统可以逐步利用历史证据和 runbook

任务：

1. `in_progress` 提升 issue 分类和环境提取稳定性
2. `planned` 业务 ID、错误码、评论上下文的强化提取
3. `planned` 历史案例检索
4. `planned` runbook 检索

完成标准：

1. 常见 issue 在自由文本下也能稳定进入正确流程
2. AI 不直接替代规则和权限边界

## 阶段 6: 工程化收口

目标：

1. 可持续开发、测试和部署

任务：

1. `planned` CI
2. `planned` 发布流程
3. `planned` 监控与指标（结合 PRD §3.2 的业务度量基线持续观测）

注意：`管理后台认证` 已前置到阶段 4，不再在此阶段。

完成标准：

1. 可重复构建
2. 可持续部署
3. 可基本运维

## 下一步建议顺序

如果按当前代码基线继续推进，建议严格按下面顺序做：

1. 选一个真实仓库做试点联调，并采集 MVP 基线度量；试点 issue 来源需覆盖研发 / QA / 产品三类
2. 在试点数据反馈下实现 `snapshot-first` 证据采集（含 §7.4 默认值配置化）
3. artifact 保留与清理策略、采集依赖降级路径
4. 多份 evidence / artifact 的编排与展示增强
5. GitHub 汇总评论增强（状态、证据数量、系统链接）
6. 权限矩阵升级：统一授权引擎 + 脱敏/分级 + 审批/JIT + 访问控制（prod 上线前置）
7. AI 质量与知识增强（包含 AI 摘要层）
8. 工程化收口

原因：

1. 真实试点的信息价值远大于继续堆能力；没有试点反馈的 snapshot 策略都是工程拍脑袋
2. 当前最真实的需求是”先把日志保住”
3. 如果还停留在 query-first，日志 rotate 后系统价值会大幅下降
4. DiagBot 要守住”自动化分析与证据服务”的边界，不要把系统页漂移成排查工作台
5. 存储策略与降级路径不是”工程化尾声”，是第一次真实采集就会暴露的硬问题
6. 安全治理（含基础认证）必须在真正用于 `prod` 前补齐，不能放到工程化阶段

## 进度更新规则

后续每次开发完成后，都应更新这份文档：

1. 把对应任务从 `planned` 改成 `done`
2. 如果任务拆分了，就补更细的子项
3. 如果被外部条件卡住，改成 `blocked` 并注明原因
4. 如果产品方向又发生变化，优先修改“当前产品主线”和“分阶段执行计划”
