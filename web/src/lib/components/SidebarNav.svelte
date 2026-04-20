<script lang="ts">
	import { page } from '$app/stores';
	import Icon from './Icon.svelte';

	export let items: Array<{
		href: string;
		label: string;
		icon: 'issue' | 'dashboard' | 'approval' | 'settings' | 'play';
	}> = [];

	function isActive(pathname: string, href: string): boolean {
		if (href === '/issues') return pathname === '/issues' || pathname.startsWith('/issues/');
		if (href === '/') return pathname === '/';
		return pathname === href || pathname.startsWith(`${href}/`);
	}
</script>

<nav class="nav" aria-label="主导航">
	{#each items as item}
		{@const active = isActive($page.url.pathname, item.href)}
		<a
			class="nav-link"
			href={item.href}
			aria-current={active ? 'page' : undefined}
		>
			<span class="nav-icon"><Icon name={item.icon} size={16} /></span>
			<span class="nav-label">{item.label}</span>
		</a>
	{/each}
</nav>
