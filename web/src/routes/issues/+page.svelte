<script lang="ts">
	import { onMount } from 'svelte';

	import StatusPill from '$lib/components/StatusPill.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { dashboardStore } from '$lib/stores/dashboard';
	import type { IssueSummary } from '$lib/types';

	onMount(() => {
		dashboardStore.load();
	});

	let query = '';
	let envFilter = 'all';
	let statusFilter = 'all';

	function uniqueValues(issues: IssueSummary[], key: 'environment' | 'status'): string[] {
		const set = new Set<string>();
		for (const issue of issues) {
			if (issue[key]) set.add(issue[key]);
		}
		return Array.from(set).sort();
	}

	function matches(issue: IssueSummary, q: string, env: string, status: string): boolean {
		if (env !== 'all' && issue.environment !== env) return false;
		if (status !== 'all' && issue.status !== status) return false;
		if (!q.trim()) return true;
		const needle = q.toLowerCase();
		return (
			`${issue.org}/${issue.repo}#${issue.number}`.toLowerCase().includes(needle) ||
			(issue.title || '').toLowerCase().includes(needle) ||
			(issue.openedBy || '').toLowerCase().includes(needle)
		);
	}

	$: allIssues = $dashboardStore.data.issues;
	$: envOptions = uniqueValues(allIssues, 'environment');
	$: statusOptions = uniqueValues(allIssues, 'status');
	$: filtered = allIssues.filter((issue) => matches(issue, query, envFilter, statusFilter));
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">Issues</h2>
		<p class="page-copy">
			所有流入 DiagBot 的 issue。点进任意条看分析结果、证据列表和原始 artifact 下载。
		</p>
	</div>
	<div class="subtle">共 {allIssues.length} 条，当前筛选 {filtered.length}</div>
</div>

{#if $dashboardStore.error}
	<div class="banner error" role="alert">
		Issue 列表加载失败。{$dashboardStore.error}
	</div>
{/if}

<div class="filter-bar">
	<label class="field" style="flex:1 1 260px; display:flex; align-items:center; gap:8px;">
		<Icon name="search" size={16} />
		<input
			class="input"
			type="search"
			placeholder="按 repo、标题、提交人搜索"
			bind:value={query}
			aria-label="搜索 issue"
		/>
	</label>
	<label class="field">
		<select class="select" bind:value={envFilter} aria-label="按环境筛选">
			<option value="all">全部环境</option>
			{#each envOptions as env}
				<option value={env}>{env}</option>
			{/each}
		</select>
	</label>
	<label class="field">
		<select class="select" bind:value={statusFilter} aria-label="按状态筛选">
			<option value="all">全部状态</option>
			{#each statusOptions as status}
				<option value={status}>{status}</option>
			{/each}
		</select>
	</label>
</div>

<section class="card" style="padding: 0;">
	{#if $dashboardStore.loading}
		<div class="stack tight" style="padding: 16px;">
			<Skeleton height="2.5rem" /><Skeleton height="2.5rem" /><Skeleton height="2.5rem" />
		</div>
	{:else if allIssues.length === 0}
		<div style="padding: 24px;">
			<EmptyState
				title="还没有 issue 进入 DiagBot"
				hint="当 GitHub App 收到第一条 issue webhook，或你通过 diagnostics/query 接口手动触发后，这里会出现。"
				icon="issue"
			/>
		</div>
	{:else if filtered.length === 0}
		<div style="padding: 24px;">
			<EmptyState title="没有命中筛选条件" hint={'试试清空搜索，或切换到"全部环境 / 全部状态"。'} icon="search" />
		</div>
	{:else}
		<table class="table">
			<caption class="sr-only">Issue 列表</caption>
			<thead>
				<tr>
					<th scope="col">Issue</th>
					<th scope="col">项目</th>
					<th scope="col">环境</th>
					<th scope="col">证据</th>
					<th scope="col">级别</th>
					<th scope="col">状态</th>
					<th scope="col">更新</th>
				</tr>
			</thead>
			<tbody>
				{#each filtered as issue}
					<tr>
						<td>
							<a href={`/issues/${issue.org}/${issue.repo}/${issue.number}`} class="issue-ref">
								{issue.org}/{issue.repo}#{issue.number}
							</a>
							<div class="issue-title" title={issue.title}>{issue.title}</div>
						</td>
						<td class="subtle">{issue.project || '—'}</td>
						<td class="subtle">{issue.environment || '—'}</td>
						<td>
							<span class="count-badge" class:zero={!issue.evidenceCount}>
								{issue.evidenceCount ?? 0}
							</span>
						</td>
						<td class="subtle">{issue.severity || '—'}</td>
						<td><StatusPill value={issue.status} /></td>
						<td class="subtle"><RelativeTime value={issue.updatedAt} /></td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}
</section>

<style>
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		padding: 0;
		margin: -1px;
		overflow: hidden;
		clip: rect(0, 0, 0, 0);
		white-space: nowrap;
		border: 0;
	}
</style>
