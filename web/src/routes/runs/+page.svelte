<script lang="ts">
	import { onMount } from 'svelte';

	import StatusPill from '$lib/components/StatusPill.svelte';
	import { dashboardStore } from '$lib/stores/dashboard';

	onMount(() => {
		dashboardStore.load();
	});
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">Runs</h2>
		<p class="page-copy">
			Each row is a diagnostic execution. In a later iteration this page should expose evidence counts,
			log source usage, and AI fallback reasons.
		</p>
	</div>
</div>

<section class="card">
	<table class="table">
		<thead>
			<tr>
				<th>Run</th>
				<th>Trigger</th>
				<th>Status</th>
				<th>Approval</th>
				<th>Requested By</th>
				<th>Created</th>
			</tr>
		</thead>
		<tbody>
			{#each $dashboardStore.data.runs as run}
				<tr>
					<td>{run.issueRef}</td>
					<td>{run.triggerType}</td>
					<td><StatusPill value={run.status} /></td>
					<td><StatusPill value={run.approvalStatus} /></td>
					<td>{run.requestedBy}</td>
					<td>{new Date(run.createdAt).toLocaleString()}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</section>
