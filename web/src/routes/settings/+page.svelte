<script lang="ts">
	import { onMount } from 'svelte';

	import Skeleton from '$lib/components/Skeleton.svelte';
	import { dashboardStore } from '$lib/stores/dashboard';

	onMount(() => {
		dashboardStore.load();
	});
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">配置</h2>
		<p class="page-copy">
			当前 DiagBot 加载的仓库、项目与日志源概览（只读）。编辑能力暂未开放，配置通过 YAML 管理。
		</p>
	</div>
</div>

<div class="grid two">
	<section class="card strong stack">
		<header class="card-head">
			<div>
				<h3 class="card-title">接入规模</h3>
				<p class="card-sub">当前 YAML 配置加载到的对象数量</p>
			</div>
		</header>
		{#if $dashboardStore.loading}
			<Skeleton height="2.5rem" />
		{:else}
			<dl class="meta-row" style="padding: 0; border: none;">
				<div class="meta-cell"><dt>组织</dt><dd>{$dashboardStore.data.config.organizations}</dd></div>
				<div class="meta-cell"><dt>仓库</dt><dd>{$dashboardStore.data.config.repositories}</dd></div>
				<div class="meta-cell"><dt>项目</dt><dd>{$dashboardStore.data.config.projects}</dd></div>
				<div class="meta-cell"><dt>日志源</dt><dd>{$dashboardStore.data.config.logSources}</dd></div>
			</dl>
		{/if}
		<p class="subtle">
			修改需编辑 <span class="mono">examples/config/diagbot.example.yaml</span>（或线上部署的 CONFIG_FILE），重启服务生效。
		</p>
	</section>

	<section class="card stack">
		<header class="card-head">
			<div>
				<h3 class="card-title">策略默认</h3>
				<p class="card-sub">解析与采集的当前默认值</p>
			</div>
		</header>
		<dl class="meta-row" style="padding: 0; border: none;">
			<div class="meta-cell"><dt>解析模式</dt><dd>ai_first（规则兜底）</dd></div>
			<div class="meta-cell"><dt>Prod 自动采集</dt><dd>关闭（仅受限快照）</dd></div>
			<div class="meta-cell"><dt>最大回溯</dt><dd>7 天</dd></div>
			<div class="meta-cell"><dt>默认窗口</dt><dd>prod ±15 分钟 / 其他 ±30 分钟</dd></div>
		</dl>
		<p class="subtle">
			Parser 的行为调试在 <a href="/playground" class="inline-link">Parser 调试</a> 页。
		</p>
	</section>
</div>

<style>
	.inline-link {
		color: var(--mint);
		text-decoration: underline;
		text-underline-offset: 3px;
	}
</style>
