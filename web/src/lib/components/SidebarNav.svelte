<script lang="ts">
	import { page } from '$app/stores';

	export let items: Array<{ href: string; kicker: string; label: string }> = [];
</script>

<nav class="nav">
	{#each items as item}
		<a
			class:active={$page.url.pathname === item.href}
			class="nav-link"
			href={item.href}
		>
			<span class="nav-kicker">{item.kicker}</span>
			<span class="nav-label">{item.label}</span>
		</a>
	{/each}
</nav>
