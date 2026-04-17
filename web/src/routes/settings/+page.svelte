<script lang="ts">
	import { onMount } from 'svelte';

	import { parseIssuePreview } from '$lib/api';
	import { dashboardStore } from '$lib/stores/dashboard';
	import type { ParseResult } from '$lib/types';

	onMount(() => {
		dashboardStore.load();
	});

	let title = '[diag] checkout failures after rollout';
	let defaultProject = 'checkout-service';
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
			const response = await parseIssuePreview({ title, body, defaultProject });
			preview = response.result;
		} catch (error) {
			previewError = error instanceof Error ? error.message : 'unknown parse error';
		} finally {
			previewLoading = false;
		}
	}
</script>

<div class="page-head">
	<div>
		<h2 class="page-title">Settings Shape</h2>
		<p class="page-copy">
			This page is intentionally static-first. It shows the current contract before wiring the real
			config editor and policy mutation flows.
		</p>
	</div>
</div>

<div class="grid two">
	<section class="card strong stack">
		<div>
			<div class="eyebrow">Config Summary</div>
			<h3>Repository and parser footprint</h3>
		</div>
		<div class="panel-row">
			<div class="chip">Organizations {$dashboardStore.data.config.organizations}</div>
			<div class="chip">Repositories {$dashboardStore.data.config.repositories}</div>
			<div class="chip">Projects {$dashboardStore.data.config.projects}</div>
			<div class="chip">Log Sources {$dashboardStore.data.config.logSources}</div>
		</div>
		<p class="muted">
			The real settings model should edit repo bindings, field aliases, approval policy, and AI fallback
			thresholds from the Go API.
		</p>
	</section>

	<section class="card stack">
		<div>
			<div class="eyebrow">Policy Defaults</div>
			<h3>Rule-first parser contract</h3>
		</div>
		<div class="panel-row">
			<div class="chip">Mode: rule_first</div>
			<div class="chip">AI fallback: enabled</div>
			<div class="chip">Prod auto-collection: disabled</div>
			<div class="chip">Max lookback: 7 days</div>
		</div>
		<p class="muted">
			The parser should only ask AI to fill gaps after heading-based extraction, schema validation, and
			repo policy checks fail to produce a safe result.
		</p>
	</section>
</div>

<section class="card stack" style="margin-top: 18px;">
	<div class="page-head" style="margin-bottom: 0;">
		<div>
			<div class="eyebrow">Parser Playground</div>
			<h3 style="margin: 10px 0 6px;">Preview rule-first extraction before AI fallback.</h3>
			<p class="page-copy">
				This is the operator view for issue-body normalization. It lets you test template drift and see
				whether the current markdown would still parse cleanly.
			</p>
		</div>
		<button class="button" disabled={previewLoading} on:click={runPreview}>
			{previewLoading ? 'Parsing…' : 'Run Parse Preview'}
		</button>
	</div>

	<div class="grid two">
		<div class="stack">
			<label class="field">
				<span class="label">Title</span>
				<input class="input" bind:value={title} />
			</label>

			<label class="field">
				<span class="label">Default Project</span>
				<input class="input" bind:value={defaultProject} />
			</label>

			<label class="field">
				<span class="label">Issue Markdown</span>
				<textarea class="textarea" bind:value={body}></textarea>
			</label>
		</div>

		<div class="stack">
			{#if previewError}
				<div class="card">
					<div class="eyebrow">Parse Error</div>
					<p class="muted">{previewError}</p>
				</div>
			{/if}

			{#if preview}
				<div class="kv">
					<div class="kv-item">
						<div class="kv-key">Project</div>
						<div class="kv-value">{preview.fields.project || 'n/a'}</div>
					</div>
					<div class="kv-item">
						<div class="kv-key">Environment</div>
						<div class="kv-value">{preview.fields.environment || 'n/a'}</div>
					</div>
					<div class="kv-item">
						<div class="kv-key">Time Range</div>
						<div class="kv-value">{preview.fields.timeRangeRaw || 'n/a'}</div>
					</div>
					<div class="kv-item">
						<div class="kv-key">Identifier</div>
						<div class="kv-value">
							{preview.fields.identifierType || 'n/a'} {preview.fields.identifierValue || ''}
						</div>
					</div>
					<div class="kv-item">
						<div class="kv-key">Severity</div>
						<div class="kv-value">{preview.fields.severity || 'n/a'}</div>
					</div>
					<div class="kv-item">
						<div class="kv-key">Confidence</div>
						<div class="kv-value">{Math.round(preview.confidence * 100)}%</div>
					</div>
				</div>

				<div class="panel-row">
					<div class="chip">Missing: {preview.missingFields.length ? preview.missingFields.join(', ') : 'none'}</div>
					<div class="chip">AI fallback: {preview.needsAIFallback ? 'required' : 'not required'}</div>
				</div>

				<div class="card">
					<div class="eyebrow">Symptom</div>
					<p class="muted">{preview.fields.symptom || 'n/a'}</p>
				</div>
			{:else}
				<div class="card">
					<div class="eyebrow">Preview Empty</div>
					<p class="muted">Run the parser to see normalized fields, confidence, and missing field detection.</p>
				</div>
			{/if}
		</div>
	</div>
</section>
