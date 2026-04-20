<script lang="ts">
	export let items: Array<{ label: string; href?: string }> = [];
</script>

<nav class="breadcrumb" aria-label="面包屑">
	{#each items as item, i}
		{#if i > 0}
			<span class="breadcrumb-sep" aria-hidden="true"></span>
		{/if}
		{#if item.href}
			<a href={item.href}>{item.label}</a>
		{:else}
			<span>{item.label}</span>
		{/if}
	{/each}
</nav>
