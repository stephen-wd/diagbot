<script lang="ts">
	import { onMount } from 'svelte';

	import StatCard from '$lib/components/StatCard.svelte';
	import StatusPill from '$lib/components/StatusPill.svelte';
	import { dashboardStore } from '$lib/stores/dashboard';

	onMount(() => {
		dashboardStore.load();
	});
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">Issue-driven diagnostics without a human grep relay.</h2>
		<p class="page-copy">
			This console is the operational layer behind the GitHub App. It tracks repository rollout,
			queue pressure, approval debt, and whether the parser can stay rule-first before AI fallback
			kicks in.
		</p>
	</div>
</div>

{#if $dashboardStore.error}
	<section class="card">
		<div class="eyebrow">API Fallback</div>
		<p class="muted">
			The API could not be reached, so the UI is rendering the local seed state. {$dashboardStore.error}
		</p>
	</section>
{/if}

<section class="grid stats">
	<StatCard eyebrow="Repositories" value={String($dashboardStore.data.stats.repositories)} copy="GitHub App rollout surface" />
	<StatCard eyebrow="Open Issues" value={String($dashboardStore.data.stats.openIssues)} copy="Issues currently tracked by DiagBot" />
	<StatCard eyebrow="Active Runs" value={String($dashboardStore.data.stats.queuedRuns)} copy="Queued, blocked, or running diagnostics" />
	<StatCard eyebrow="Approvals" value={String($dashboardStore.data.stats.awaitingApprovals)} copy="Prod requests waiting on policy" />
</section>

<div class="grid two" style="margin-top: 18px;">
	<section class="card">
		<div class="page-head" style="margin-bottom: 12px;">
			<div>
				<div class="eyebrow">Recent Issues</div>
				<p class="page-copy">What the org is asking DiagBot to inspect right now.</p>
			</div>
		</div>
		<table class="table">
			<thead>
				<tr>
					<th>Issue</th>
					<th>Env</th>
					<th>Status</th>
				</tr>
			</thead>
			<tbody>
				{#each $dashboardStore.data.issues.slice(0, 5) as issue}
					<tr>
						<td>
							<div>{issue.org}/{issue.repo}#{issue.number}</div>
							<div class="muted">{issue.title}</div>
						</td>
						<td>{issue.environment}</td>
						<td><StatusPill value={issue.status} /></td>
					</tr>
				{/each}
			</tbody>
		</table>
	</section>

	<section class="card">
		<div class="page-head" style="margin-bottom: 12px;">
			<div>
				<div class="eyebrow">Webhook Traffic</div>
				<p class="page-copy">Recent deliveries that changed issue or run state.</p>
			</div>
		</div>
		<table class="table">
			<thead>
				<tr>
					<th>Event</th>
					<th>Issue</th>
					<th>Received</th>
				</tr>
			</thead>
			<tbody>
				{#each $dashboardStore.data.recent as event}
					<tr>
						<td>
							<div>{event.eventName}.{event.action}</div>
							<div class="muted">{event.repo}</div>
						</td>
						<td>{event.issueRef}</td>
						<td>{new Date(event.receivedAt).toLocaleString()}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</section>
</div>
