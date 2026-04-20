<script lang="ts">
	import { page } from '$app/stores';
	import { onMount } from 'svelte';

	import StatusPill from '$lib/components/StatusPill.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import Breadcrumb from '$lib/components/Breadcrumb.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { fetchIssueDetail } from '$lib/api';
	import type { IssueDetailResponse, EvidenceSummary } from '$lib/types';

	let loading = true;
	let error: string | null = null;
	let detail: IssueDetailResponse | null = null;
	let sourceFilter = 'all';
	let evidenceStatusFilter = 'all';
	let evidenceQuery = '';

	onMount(async () => {
		try {
			const { org = '', repo = '', number = '0' } = $page.params;
			if (!org || !repo || !number) {
				throw new Error('参数缺失');
			}
			detail = await fetchIssueDetail(org, repo, Number(number));
		} catch (err) {
			error = err instanceof Error ? err.message : 'unknown error';
		} finally {
			loading = false;
		}
	});

	function formatBytes(value?: number): string {
		if (!value || value <= 0) return '—';
		if (value < 1024) return `${value} B`;
		if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
		return `${(value / (1024 * 1024)).toFixed(1)} MB`;
	}

	function githubIssueUrl(org: string, repo: string, number: number): string {
		return `https://github.com/${org}/${repo}/issues/${number}`;
	}

	function formatAbsolute(value?: string): string {
		if (!value) return '—';
		const parsed = new Date(value);
		if (Number.isNaN(parsed.getTime())) return value;
		return parsed.toLocaleString('zh-CN');
	}

	function buildTimeline(evidence: EvidenceSummary[]) {
		return [...evidence]
			.sort((a, b) => {
				const aT = new Date(a.capturedAt || 0).getTime();
				const bT = new Date(b.capturedAt || 0).getTime();
				return bT - aT;
			})
			.map((ev) => ({
				id: ev.id,
				title: ev.summary || `采集快照 ${ev.sourceRef}`,
				capturedAt: ev.capturedAt,
				status: ev.status,
				lineCount: ev.lineCount,
				truncated: ev.truncated
			}));
	}

	function uniqueEvidenceValues(evidence: EvidenceSummary[], key: 'sourceRef' | 'status'): string[] {
		const values = new Set<string>();
		for (const item of evidence) {
			if (item[key]) values.add(item[key]);
		}
		return Array.from(values).sort();
	}

	function matchesEvidence(item: EvidenceSummary, source: string, status: string, query: string): boolean {
		if (source !== 'all' && item.sourceRef !== source) return false;
		if (status !== 'all' && item.status !== status) return false;
		if (!query.trim()) return true;

		const needle = query.toLowerCase();
		return (
			item.sourceRef.toLowerCase().includes(needle) ||
			item.sourceType.toLowerCase().includes(needle) ||
			(item.summary || '').toLowerCase().includes(needle) ||
			(item.query || '').toLowerCase().includes(needle) ||
			(item.findings || []).some((finding) => finding.toLowerCase().includes(needle)) ||
			(item.nextSteps || []).some((step) => step.toLowerCase().includes(needle))
		);
	}

	function firstSummaryLine(detail: IssueDetailResponse | null): string {
		if (!detail) return '';

		for (const item of detail.evidence ?? []) {
			if (item.summary?.trim()) return item.summary.trim();
			if (item.findings && item.findings.length > 0) return item.findings[0];
			if (item.nextSteps && item.nextSteps.length > 0) return item.nextSteps[0];
		}

		return 'DiagBot 还没有生成自动摘要，先看原始 issue 和 artifact。';
	}

	function clearEvidenceFilters() {
		sourceFilter = 'all';
		evidenceStatusFilter = 'all';
		evidenceQuery = '';
	}

	$: evidence = detail?.evidence ?? [];
	$: sourceOptions = uniqueEvidenceValues(evidence, 'sourceRef');
	$: evidenceStatusOptions = uniqueEvidenceValues(evidence, 'status');
	$: filteredEvidence = evidence.filter((item) => matchesEvidence(item, sourceFilter, evidenceStatusFilter, evidenceQuery));
	$: timelineItems = buildTimeline(filteredEvidence);
	$: primaryEvidence =
		evidence.find((item) => item.summary?.trim() || (item.findings && item.findings.length > 0) || (item.nextSteps && item.nextSteps.length > 0)) ??
		evidence[0] ??
		null;
	$: summaryText = firstSummaryLine(detail);
	$: summaryFindings = primaryEvidence?.findings?.slice(0, 3) ?? [];
	$: summaryNextSteps = primaryEvidence?.nextSteps?.slice(0, 3) ?? [];
	$: hasEvidenceFilters =
		sourceFilter !== 'all' || evidenceStatusFilter !== 'all' || evidenceQuery.trim() !== '';
</script>

{#if detail}
	<Breadcrumb
		items={[
			{ label: 'Issues', href: '/issues' },
			{ label: `${detail.issue.org}/${detail.issue.repo}` },
			{ label: `#${detail.issue.number}` }
		]}
	/>
{/if}

{#if loading}
	<div class="stack">
		<Skeleton height="2rem" width="40%" />
		<Skeleton height="8rem" />
		<Skeleton height="14rem" />
	</div>
{:else if error}
	<div class="banner error" role="alert">{error}</div>
	<EmptyState title="无法加载 issue 详情" hint="请检查 API 可达性或 issue 是否存在。" icon="info" />
{:else if detail}
	<section class="card strong">
		<div class="card-head">
			<div>
				<div class="issue-ref subtle">{detail.issue.org}/{detail.issue.repo}#{detail.issue.number}</div>
				<h2 class="page-title" style="margin-top:6px;">{detail.issue.title}</h2>
			</div>
			<div class="row">
				<StatusPill value={detail.issue.status} />
				<a
					class="button secondary"
					href={githubIssueUrl(detail.issue.org, detail.issue.repo, detail.issue.number)}
					target="_blank"
					rel="noreferrer"
					aria-label="在 GitHub 打开"
				>
					<Icon name="github" size={14} />
					GitHub
				</a>
			</div>
		</div>

		<dl class="meta-row">
			<div class="meta-cell"><dt>项目</dt><dd>{detail.issue.project || '—'}</dd></div>
			<div class="meta-cell"><dt>环境</dt><dd>{detail.issue.environment || '—'}</dd></div>
			<div class="meta-cell"><dt>级别</dt><dd>{detail.issue.severity || '—'}</dd></div>
			<div class="meta-cell"><dt>提交人</dt><dd>{detail.issue.openedBy || '—'}</dd></div>
			<div class="meta-cell">
				<dt>创建时间</dt>
				<dd><RelativeTime value={detail.issue.createdAt || detail.issue.updatedAt} /></dd>
			</div>
			<div class="meta-cell">
				<dt>最近更新</dt>
				<dd><RelativeTime value={detail.issue.updatedAt} /></dd>
			</div>
			<div class="meta-cell">
				<dt>证据数</dt>
				<dd><span class="count-badge" class:zero={!evidence.length}>{evidence.length}</span></dd>
			</div>
		</dl>

		<div class="row" style="margin-top: 14px;">
			<button class="button" disabled aria-disabled="true" title="即将推出">
				<Icon name="rerun" size={14} /> 重新采集
			</button>
			<button class="button ghost" disabled aria-disabled="true" title="即将推出">
				<Icon name="expand" size={14} /> 扩大时间窗口
			</button>
			<button class="button ghost" disabled aria-disabled="true" title="即将推出">
				<Icon name="play" size={14} /> 重新分析
			</button>
			<span class="subtle" style="margin-left:auto;">操作即将开放；目前研发的排查动作在自己工作流完成。</span>
		</div>
	</section>

	<div class="grid two detail-grid" style="margin-top: 18px;">
		<section class="card strong stack">
			<header class="card-head">
				<div>
					<h3 class="card-title">DiagBot 摘要</h3>
					<p class="card-sub">优先展示当前这条 issue 的最近结论和建议动作</p>
				</div>
			</header>

			{#if primaryEvidence}
				<p class="summary-copy">{summaryText}</p>

				<dl class="meta-row compact">
					<div class="meta-cell"><dt>最近证据源</dt><dd>{primaryEvidence.sourceRef}</dd></div>
					<div class="meta-cell"><dt>采集状态</dt><dd><StatusPill value={primaryEvidence.status} /></dd></div>
					<div class="meta-cell"><dt>采集时间</dt><dd><RelativeTime value={primaryEvidence.capturedAt} /></dd></div>
					<div class="meta-cell"><dt>artifact 大小</dt><dd>{formatBytes(primaryEvidence.artifactSize)}</dd></div>
				</dl>

				{#if summaryFindings.length > 0}
					<div class="detail-block">
						<div class="detail-label">当前发现</div>
						<ul class="detail-list">
							{#each summaryFindings as finding}
								<li>{finding}</li>
							{/each}
						</ul>
					</div>
				{/if}

				{#if summaryNextSteps.length > 0}
					<div class="detail-block">
						<div class="detail-label">建议动作</div>
						<ul class="detail-list">
							{#each summaryNextSteps as step}
								<li>{step}</li>
							{/each}
						</ul>
					</div>
				{/if}
			{:else}
				<EmptyState
					title="还没有自动摘要"
					hint="证据采集完成后，这里会优先展示 DiagBot 的结论和建议。"
					icon="info"
				/>
			{/if}
		</section>

		<section class="card stack">
			<header class="card-head">
				<div>
					<h3 class="card-title">原始 Issue</h3>
					<p class="card-sub">保留 GitHub 上的原始上下文，避免只看摘要误判</p>
				</div>
			</header>

			<div class="context-meta">
				<span>提交人 {detail.issue.openedBy || '—'}</span>
				<span>创建于 <RelativeTime value={detail.issue.createdAt || detail.issue.updatedAt} /></span>
				<span title={formatAbsolute(detail.issue.createdAt || detail.issue.updatedAt)}>
					精确时间 {formatAbsolute(detail.issue.createdAt || detail.issue.updatedAt)}
				</span>
			</div>

			<pre class="issue-body">{detail.issue.body || 'GitHub issue 没有正文。'}</pre>
		</section>
	</div>

	<section class="card stack" style="margin-top: 18px;">
		<header class="card-head">
			<div>
				<h3 class="card-title">活动时间线</h3>
				<p class="card-sub">DiagBot 在这个 issue 上做了什么</p>
			</div>
				<div class="subtle">显示 {timelineItems.length} / {evidence.length}</div>
			</header>
			{#if evidence.length === 0}
				<EmptyState title="还没有活动记录" hint="证据采集成功后，会按时间倒序显示在这里。" icon="info" />
			{:else if timelineItems.length === 0}
				<EmptyState title="当前筛选下没有活动" hint="清空证据筛选后可看到完整时间线。" icon="search" />
		{:else}
			<ul class="timeline">
				{#each timelineItems as item}
					<li class="timeline-item">
						<span class="timeline-dot" class:muted={item.status !== 'success'}></span>
						<div class="timeline-body">
							<span class="timeline-title">{item.title}</span>
							<span class="timeline-meta">
								<RelativeTime value={item.capturedAt} /> · {item.lineCount} 行
								{#if item.truncated} · 已截断{/if}
								· <StatusPill value={item.status} />
							</span>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<section class="card stack" style="margin-top: 18px;">
		<header class="card-head">
				<div>
					<h3 class="card-title">证据快照</h3>
					<p class="card-sub">{filteredEvidence.length} / {evidence.length} 份 artifact · 按源和状态筛选浏览</p>
				</div>
			</header>

			{#if evidence.length === 0}
				<EmptyState
					title="尚未采集到证据"
					hint="DiagBot 会在解析完成且未被审批阻塞后自动采集；如果长期停在这个状态，请检查 Planner 日志。"
				icon="info"
			/>
		{:else}
			<div class="filter-bar evidence-toolbar">
				<label class="field" style="flex:1 1 220px;">
					<input
						class="input"
						type="search"
						placeholder="按源、摘要、查询词搜索"
						bind:value={evidenceQuery}
						aria-label="搜索证据"
					/>
				</label>
				<label class="field">
					<select class="select" bind:value={sourceFilter} aria-label="按证据源筛选">
						<option value="all">全部证据源</option>
						{#each sourceOptions as source}
							<option value={source}>{source}</option>
						{/each}
					</select>
				</label>
				<label class="field">
					<select class="select" bind:value={evidenceStatusFilter} aria-label="按证据状态筛选">
						<option value="all">全部状态</option>
						{#each evidenceStatusOptions as status}
							<option value={status}>{status}</option>
						{/each}
					</select>
				</label>
				{#if hasEvidenceFilters}
					<button class="button secondary" type="button" on:click={clearEvidenceFilters}>
						清空筛选
					</button>
				{/if}
			</div>

			{#if filteredEvidence.length === 0}
				<EmptyState title="没有命中当前证据筛选" hint="可以清空筛选，或换一个源 / 状态继续看。" icon="search" />
			{:else}
			<div class="stack">
				{#each filteredEvidence as evidence}
					<article class="card evidence-card">
						<header class="card-head">
							<div>
								<div class="row">
									<span class="chip accent mono">{evidence.sourceRef}</span>
									<span class="chip mono">{evidence.sourceType}</span>
									<StatusPill value={evidence.status} />
									{#if evidence.truncated}
										<span class="chip warn">已截断</span>
									{/if}
								</div>
								<h4 style="margin: 10px 0 4px;">{evidence.summary || '证据快照'}</h4>
							</div>
							{#if evidence.artifactUrl}
								<a class="button secondary" href={evidence.artifactUrl} target="_blank" rel="noreferrer">
									<Icon name="download" size={14} />
									下载原始文件
								</a>
							{/if}
						</header>

						<dl class="meta-row compact">
							<div class="meta-cell"><dt>采集时间</dt><dd><RelativeTime value={evidence.capturedAt} /></dd></div>
							<div class="meta-cell"><dt>窗口开始</dt><dd title={formatAbsolute(evidence.startAt)}>{formatAbsolute(evidence.startAt)}</dd></div>
							<div class="meta-cell"><dt>窗口结束</dt><dd title={formatAbsolute(evidence.endAt)}>{formatAbsolute(evidence.endAt)}</dd></div>
							<div class="meta-cell"><dt>行数</dt><dd>{evidence.lineCount}</dd></div>
							<div class="meta-cell"><dt>artifact 大小</dt><dd>{formatBytes(evidence.artifactSize)}</dd></div>
						</dl>

						<div class="detail-block">
							<div class="detail-label">查询</div>
							<div class="detail-value mono">{evidence.query || '这次采集没有 query，属于快照保全。'}</div>
						</div>

						{#if evidence.findings && evidence.findings.length > 0}
							<div class="detail-block">
								<div class="detail-label">规则命中</div>
								<ul class="detail-list">
									{#each evidence.findings as finding}
										<li>{finding}</li>
									{/each}
								</ul>
							</div>
						{/if}

						{#if evidence.nextSteps && evidence.nextSteps.length > 0}
							<div class="detail-block">
								<div class="detail-label">建议</div>
								<ul class="detail-list">
									{#each evidence.nextSteps as step}
										<li>{step}</li>
									{/each}
								</ul>
							</div>
						{/if}

						{#if evidence.sampleLines && evidence.sampleLines.length > 0}
							<div class="detail-block">
								<div class="detail-label">日志样本</div>
								<pre class="code-block">{evidence.sampleLines.join('\n')}</pre>
							</div>
						{/if}
					</article>
				{/each}
			</div>
			{/if}
		{/if}
	</section>
{/if}
