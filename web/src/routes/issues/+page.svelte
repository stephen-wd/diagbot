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
		<h2 class="page-title">Issues</h2>
		<p class="page-copy">
			Normalized issue intake across project repositories. This is where parser quality, labels, and
			per-repo rollout drift become visible.
		</p>
	</div>
</div>

<section class="card">
	<table class="table">
		<thead>
			<tr>
				<th>Issue</th>
				<th>Project</th>
				<th>Env</th>
				<th>Severity</th>
				<th>Status</th>
				<th>Updated</th>
			</tr>
		</thead>
		<tbody>
			{#each $dashboardStore.data.issues as issue}
				<tr>
					<td>
						<div>{issue.org}/{issue.repo}#{issue.number}</div>
						<div class="muted">{issue.title}</div>
					</td>
					<td>{issue.project}</td>
					<td>{issue.environment}</td>
					<td>{issue.severity}</td>
					<td><StatusPill value={issue.status} /></td>
					<td>{new Date(issue.updatedAt).toLocaleString()}</td>
				</tr>
			{/each}
		</tbody>
	</table>
</section>
