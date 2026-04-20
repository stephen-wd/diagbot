<script lang="ts">
	import Icon from '$lib/components/Icon.svelte';
	import { parseIssuePreview } from '$lib/api';
	import type { ParseResult } from '$lib/types';

	let title = '[diag] checkout failures after rollout';
	let org = 'acme';
	let repo = 'order-service';
	let defaultProject = '';
	let body = `### Environment
prod

### Time Range
2026-04-17 10:20 ~ 10:35 UTC+7

### Identifier Type
trace_id

### Identifier Value
abc123

### Severity
sev2

### Symptom
POST /api/orders returned 500 for three users`;
	let preview: ParseResult | null = null;
	let previewError: string | null = null;
	let previewLoading = false;

	async function runPreview() {
		previewLoading = true;
		previewError = null;
		try {
			const response = await parseIssuePreview({ org, repo, title, body, defaultProject });
			preview = response.result;
		} catch (error) {
			previewError = error instanceof Error ? error.message : '解析失败';
		} finally {
			previewLoading = false;
		}
	}
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">Parser 调试</h2>
		<p class="page-copy">
			本地测试 issue 正文的规则/AI 解析结果——用于验证模板漂移、规则兜底、AI 抽取置信度。此页<b>不写回 GitHub</b>，也不触发真实采集。
		</p>
	</div>
	<button class="button" disabled={previewLoading} on:click={runPreview}>
		{#if previewLoading}
			<Icon name="spinner" size={14} /> 解析中…
		{:else}
			<Icon name="play" size={14} /> 运行解析
		{/if}
	</button>
</div>

<div class="grid two">
	<section class="card stack">
		<header class="card-head">
			<div>
				<h3 class="card-title">输入</h3>
				<p class="card-sub">可以粘贴真实 issue 的 org / repo / 标题 / 正文</p>
			</div>
		</header>

		<label class="field">
			<span class="label">组织</span>
			<input class="input" bind:value={org} />
		</label>
		<label class="field">
			<span class="label">仓库</span>
			<input class="input" bind:value={repo} />
		</label>
		<label class="field">
			<span class="label">标题</span>
			<input class="input" bind:value={title} />
		</label>
		<label class="field">
			<span class="label">默认项目（可空）</span>
			<input class="input" bind:value={defaultProject} />
		</label>
		<label class="field">
			<span class="label">Issue 正文（Markdown）</span>
			<textarea class="textarea" bind:value={body}></textarea>
		</label>
	</section>

	<section class="card stack">
		<header class="card-head">
			<div>
				<h3 class="card-title">解析结果</h3>
				<p class="card-sub">规则抽取 + 必要时触发 AI 兜底</p>
			</div>
		</header>

		{#if previewError}
			<div class="banner error" role="alert">{previewError}</div>
		{/if}

		{#if preview}
			<dl class="meta-row" style="padding-top:0;">
				<div class="meta-cell"><dt>项目</dt><dd>{preview.fields.project || '—'}</dd></div>
				<div class="meta-cell"><dt>环境</dt><dd>{preview.fields.environment || '—'}</dd></div>
				<div class="meta-cell"><dt>时间范围</dt><dd class="mono">{preview.fields.timeRangeRaw || '—'}</dd></div>
				<div class="meta-cell">
					<dt>标识</dt>
					<dd class="mono">{preview.fields.identifierType || '—'} {preview.fields.identifierValue || ''}</dd>
				</div>
				<div class="meta-cell"><dt>级别</dt><dd>{preview.fields.severity || '—'}</dd></div>
				<div class="meta-cell"><dt>置信度</dt><dd>{Math.round(preview.confidence * 100)}%</dd></div>
			</dl>
			<div class="row">
				<span class="chip">缺失字段：{preview.missingFields.length ? preview.missingFields.join(', ') : '无'}</span>
				<span class="chip" class:accent={preview.needsAIFallback}>
					AI 兜底：{preview.needsAIFallback ? '需要' : '不需要'}
				</span>
			</div>
			{#if preview.fields.symptom}
				<div class="stack tight">
					<div class="eyebrow">症状</div>
					<p class="muted">{preview.fields.symptom}</p>
				</div>
			{/if}
		{:else}
			<p class="subtle">点击右上角"运行解析"查看字段抽取结果、置信度与缺失字段提示。</p>
		{/if}
	</section>
</div>
