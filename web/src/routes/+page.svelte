<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';

	onMount(() => {
		void goto('/issues', { replaceState: true });
	});
</script>

<svelte:head>
	<meta http-equiv="refresh" content="0;url=/issues" />
</svelte:head>

<section class="card strong stack" style="max-width: 720px;">
	<div>
		<h2 class="page-title">跳转到 Issue 列表</h2>
		<p class="page-copy">
			DiagBot 的默认入口已经切到 issue 结果页。若浏览器没有自动跳转，继续前往
			<a href="/issues">/issues</a>。
		</p>
	</div>
</section>
