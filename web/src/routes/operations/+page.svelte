<script lang="ts">
	import { onMount } from 'svelte';

	import StatCard from '$lib/components/StatCard.svelte';
	import StatusPill from '$lib/components/StatusPill.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import { dashboardStore } from '$lib/stores/dashboard';

	onMount(() => {
		dashboardStore.load();
	});
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">运营概览</h2>
		<p class="page-copy">
			这是给 DiagBot 运营者看的次级视图，用来观察 webhook、排队和审批压力。研发排查问题时，默认从
			<a href="/issues" class="inline-link">issue 列表</a> 进入。
		</p>
	</div>
</div>

{#if $dashboardStore.error}
	<div class="banner error" role="alert">
		运营概览加载失败。{$dashboardStore.error}
	</div>
{/if}

<section class="grid stats">
	{#if $dashboardStore.loading}
		<div class="card strong"><Skeleton height="2.4rem" /></div>
		<div class="card strong"><Skeleton height="2.4rem" /></div>
		<div class="card strong"><Skeleton height="2.4rem" /></div>
		<div class="card strong"><Skeleton height="2.4rem" /></div>
	{:else}
		<StatCard eyebrow="仓库" value={String($dashboardStore.data.stats.repositories)} copy="已接入 GitHub App 的仓库" />
		<StatCard eyebrow="进行中 Issue" value={String($dashboardStore.data.stats.openIssues)} copy="DiagBot 正在跟踪的 issue" />
		<StatCard eyebrow="排队中 Run" value={String($dashboardStore.data.stats.queuedRuns)} copy="等待、阻塞或运行中的采集" />
		<StatCard eyebrow="待审批" value={String($dashboardStore.data.stats.awaitingApprovals)} copy="扩采 / 原始 artifact 类请求" />
	{/if}
</section>

<div class="grid two" style="margin-top: 18px;">
	<section class="card">
		<header class="card-head">
			<div>
				<h3 class="card-title">最近 Issue</h3>
				<p class="card-sub">DiagBot 当前处理中的 issue</p>
			</div>
			<a class="icon-btn" href="/issues">查看全部 →</a>
		</header>
		{#if $dashboardStore.loading}
			<div class="stack tight">
				<Skeleton height="2rem" /><Skeleton height="2rem" /><Skeleton height="2rem" />
			</div>
		{:else if $dashboardStore.data.issues.length === 0}
			<EmptyState
				title="还没有 issue 流入"
				hint="当 GitHub App 收到第一条 issue webhook 后，这里会出现。"
				icon="issue"
			/>
		{:else}
			<table class="table">
				<caption class="sr-only">最近 issue</caption>
				<thead>
					<tr>
						<th scope="col">Issue</th>
						<th scope="col">环境</th>
						<th scope="col">状态</th>
					</tr>
				</thead>
				<tbody>
					{#each $dashboardStore.data.issues.slice(0, 5) as issue}
						<tr>
							<td>
								<a href={`/issues/${issue.org}/${issue.repo}/${issue.number}`} class="issue-ref">
									{issue.org}/{issue.repo}#{issue.number}
								</a>
								<div class="issue-title">{issue.title}</div>
							</td>
							<td class="subtle">{issue.environment}</td>
							<td><StatusPill value={issue.status} /></td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>

	<section class="card">
		<header class="card-head">
			<div>
				<h3 class="card-title">Webhook 流</h3>
				<p class="card-sub">最近触发状态变更的 delivery</p>
			</div>
		</header>
		{#if $dashboardStore.loading}
			<div class="stack tight">
				<Skeleton height="2rem" /><Skeleton height="2rem" />
			</div>
		{:else if $dashboardStore.data.recent.length === 0}
			<EmptyState title="尚未收到 webhook" hint="配置 GitHub App 后会看到 delivery 记录。" icon="info" />
		{:else}
			<table class="table">
				<caption class="sr-only">webhook 流</caption>
				<thead>
					<tr>
						<th scope="col">事件</th>
						<th scope="col">Issue</th>
						<th scope="col">接收时间</th>
					</tr>
				</thead>
				<tbody>
					{#each $dashboardStore.data.recent as event}
						<tr>
							<td>
								<div class="mono">{event.eventName}.{event.action}</div>
								<div class="subtle">{event.repo}</div>
							</td>
							<td class="issue-ref">{event.issueRef}</td>
							<td class="subtle"><RelativeTime value={event.receivedAt} /></td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>
</div>

<style>
	.inline-link {
		color: var(--mint);
		text-decoration: underline;
		text-decoration-color: rgba(134, 247, 194, 0.4);
		text-underline-offset: 3px;
	}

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
