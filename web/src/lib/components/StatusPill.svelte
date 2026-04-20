<script lang="ts">
	import Icon from './Icon.svelte';

	export let value = 'pending';

	const labels: Record<string, string> = {
		pending: '等待中',
		queued: '排队中',
		blocked: '已阻塞',
		needs_info: '等补充',
		awaiting_approval: '等审批',
		manual_review: '待人工',
		collecting: '采集中',
		running: '运行中',
		analyzing: '分析中',
		analyzed: '已完成',
		succeeded: '成功',
		approved: '已批准',
		failed: '失败',
		rejected: '已拒绝'
	};

	const iconMap: Record<string, 'clock' | 'spinner' | 'check' | 'x' | 'pause' | 'info'> = {
		pending: 'clock',
		queued: 'clock',
		blocked: 'pause',
		needs_info: 'info',
		awaiting_approval: 'clock',
		manual_review: 'info',
		collecting: 'spinner',
		running: 'spinner',
		analyzing: 'spinner',
		analyzed: 'check',
		succeeded: 'check',
		approved: 'check',
		failed: 'x',
		rejected: 'x'
	};

	$: normalized = value || 'pending';
	$: displayLabel = labels[normalized] || normalized.replaceAll('_', ' ');
	$: iconName = iconMap[normalized] || 'info';
</script>

<span class={`status-pill ${normalized}`} aria-label={`状态：${displayLabel}`}>
	<Icon name={iconName} size={12} />
	{displayLabel}
</span>
