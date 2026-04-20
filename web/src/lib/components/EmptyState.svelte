<script lang="ts">
	import Icon from './Icon.svelte';

	export let title = '暂无数据';
	export let hint = '';
	export let icon: 'issue' | 'info' | 'search' | 'approval' = 'info';
</script>

<div class="empty" role="status">
	<div class="empty-icon" aria-hidden="true">
		<Icon name={icon} size={28} />
	</div>
	<p class="empty-title">{title}</p>
	{#if hint}
		<p class="empty-hint">{hint}</p>
	{/if}
	<slot />
</div>

<style>
	.empty-icon {
		display: inline-flex;
		padding: 12px;
		border-radius: 999px;
		background: rgba(134, 247, 194, 0.08);
		color: var(--mint);
	}
</style>
