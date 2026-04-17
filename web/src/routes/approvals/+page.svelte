<script lang="ts">
	import { onMount } from 'svelte';

	import { decideApproval } from '$lib/api';
	import StatusPill from '$lib/components/StatusPill.svelte';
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
			await decideApproval(id, decision, 'diagbot-ui', decision === 'approve' ? 'Approved from admin console' : 'Rejected from admin console');
			await dashboardStore.load();
		} catch (error) {
			actionError = error instanceof Error ? error.message : 'unknown action failure';
		} finally {
			pendingId = null;
		}
	}
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">Approvals</h2>
		<p class="page-copy">
			Prod log collection should be explicit. This queue is the visible boundary between repository
			access and operational access.
		</p>
	</div>
</div>

{#if actionError}
	<section class="card">
		<div class="eyebrow">Action Error</div>
		<p class="muted">{actionError}</p>
	</section>
{/if}

<section class="card">
	<table class="table">
		<thead>
			<tr>
				<th>Issue</th>
				<th>Requested From</th>
				<th>Status</th>
				<th>Requested By</th>
				<th>Created</th>
				<th>Action</th>
			</tr>
		</thead>
		<tbody>
			{#each $dashboardStore.data.approvals as approval}
				<tr>
					<td>{approval.issueRef}</td>
					<td>{approval.requestedFrom}</td>
					<td><StatusPill value={approval.status} /></td>
					<td>{approval.requestedBy}</td>
					<td>{new Date(approval.createdAt).toLocaleString()}</td>
					<td>
						<div class="panel-row">
							<button
								class="button"
								disabled={approval.status !== 'pending' || pendingId === approval.id}
								on:click={() => decide(approval.id, 'approve')}
							>
								Approve
							</button>
							<button
								class="button danger"
								disabled={approval.status !== 'pending' || pendingId === approval.id}
								on:click={() => decide(approval.id, 'reject')}
							>
								Reject
							</button>
						</div>
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
</section>
