<script lang="ts">
	import '$lib/../app.css';

	import SidebarNav from '$lib/components/SidebarNav.svelte';

	const items = [
		{ href: '/', kicker: 'Control', label: 'Dashboard' },
		{ href: '/issues', kicker: 'Queue', label: 'Issues' },
		{ href: '/runs', kicker: 'Runtime', label: 'Runs' },
		{ href: '/approvals', kicker: 'Policy', label: 'Approvals' },
		{ href: '/settings', kicker: 'Shape', label: 'Settings' }
	];
</script>

<svelte:head>
	<title>DiagBot Admin</title>
	<meta
		name="description"
		content="DiagBot admin console for GitHub issue diagnostics, approvals, and parser policy."
	/>
</svelte:head>

<div class="shell">
	<aside class="sidebar">
		<div class="brand">
			<div class="brand-eyebrow">Diagnostics Control Plane</div>
			<h1 class="brand-title">DiagBot</h1>
			<p class="brand-copy">
				Rule-first parsing, GitHub webhook intake, approval gates, and AI fallback visibility.
			</p>
		</div>

		<SidebarNav {items} />
	</aside>

	<main class="main">
		<slot />
	</main>
</div>
