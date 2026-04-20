<script lang="ts">
	import { onMount } from 'svelte';

	import { decideApproval } from '$lib/api';
	import StatusPill from '$lib/components/StatusPill.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { dashboardStore } from '$lib/stores/dashboard';

	let pendingId: number | null = null;
	let actionError: string | null = null;

	onMount(() => {
		dashboardStore.load();
	});

	async function decide(id: number, decision: 'approve' | 'reject') {
		pendingId = id;
		actionError = null;
		try {
			await decideApproval(
				id,
				decision,
				'diagbot-ui',
				decision === 'approve' ? '由管理后台批准' : '由管理后台拒绝'
			);
			await dashboardStore.load();
		} catch (err) {
			actionError = err instanceof Error ? err.message : '操作失败';
		} finally {
			pendingId = null;
		}
	}
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">审批</h2>
		<p class="page-copy">
			DiagBot 默认会先做受限快照保全证据。此处的审批用于 <b>查看原始 artifact</b>、<b>扩大采集窗口</b>、<b>更高风险的访问</b> 等后续动作，不阻塞首轮快照。
		</p>
	</div>
</div>

{#if actionError}
	<div class="banner error" role="alert">{actionError}</div>
{/if}

<section class="card" style="padding: 0;">
	{#if $dashboardStore.loading}
		<div class="stack tight" style="padding: 16px;">
			<Skeleton height="2.5rem" /><Skeleton height="2.5rem" />
		</div>
	{:else if $dashboardStore.data.approvals.length === 0}
		<div style="padding: 24px;">
			<EmptyState
				title="没有待处理审批"
				hint="当有人请求原始 artifact、扩窗口或扩主机时，会在这里出现。"
				icon="approval"
			/>
		</div>
	{:else}
		<table class="table">
			<caption class="sr-only">审批队列</caption>
			<thead>
				<tr>
					<th scope="col">Issue</th>
					<th scope="col">请求自</th>
					<th scope="col">状态</th>
					<th scope="col">申请人</th>
					<th scope="col">创建时间</th>
					<th scope="col">操作</th>
				</tr>
			</thead>
			<tbody>
				{#each $dashboardStore.data.approvals as approval}
					<tr>
						<td class="issue-ref">{approval.issueRef}</td>
						<td class="subtle">{approval.requestedFrom}</td>
						<td><StatusPill value={approval.status} /></td>
						<td class="subtle">{approval.requestedBy}</td>
						<td class="subtle"><RelativeTime value={approval.createdAt} /></td>
						<td>
							<div class="row">
								<button
									class="button"
									disabled={approval.status !== 'pending' || pendingId === approval.id}
									on:click={() => decide(approval.id, 'approve')}
								>
									<Icon name="check" size={14} /> 批准
								</button>
								<button
									class="button danger"
									disabled={approval.status !== 'pending' || pendingId === approval.id}
									on:click={() => decide(approval.id, 'reject')}
								>
									<Icon name="x" size={14} /> 拒绝
								</button>
							</div>
						</td>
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
