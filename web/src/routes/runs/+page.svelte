<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';

	onMount(() => {
		goto('/issues', { replaceState: true });
	});
</script>

<p class="subtle">Runs 已合并到 issue 详情页的活动时间线，正在跳转…</p>
