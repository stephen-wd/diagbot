<script lang="ts">
	import { onMount, onDestroy } from 'svelte';

	export let value: string | number | Date | null | undefined;
	export let showAbsoluteOnHover = true;

	let now = Date.now();
	let timer: ReturnType<typeof setInterval> | undefined;

	onMount(() => {
		timer = setInterval(() => {
			now = Date.now();
		}, 30000);
	});

	onDestroy(() => {
		if (timer) clearInterval(timer);
	});

	function toDate(v: typeof value): Date | null {
		if (v === null || v === undefined || v === '') return null;
		const d = v instanceof Date ? v : new Date(v);
		return isNaN(d.getTime()) ? null : d;
	}

	function format(diffMs: number, target: Date): string {
		const abs = Math.abs(diffMs);
		const minute = 60_000;
		const hour = 3_600_000;
		const day = 86_400_000;

		if (abs < minute) return '刚刚';
		if (abs < hour) {
			const m = Math.round(abs / minute);
			return diffMs > 0 ? `${m} 分钟前` : `${m} 分钟后`;
		}
		if (abs < day) {
			const h = Math.round(abs / hour);
			return diffMs > 0 ? `${h} 小时前` : `${h} 小时后`;
		}
		if (abs < day * 7) {
			const d = Math.round(abs / day);
			return diffMs > 0 ? `${d} 天前` : `${d} 天后`;
		}
		return target.toLocaleDateString('zh-CN', { year: 'numeric', month: 'short', day: 'numeric' });
	}

	$: parsed = toDate(value);
	$: diff = parsed ? now - parsed.getTime() : 0;
	$: label = parsed ? format(diff, parsed) : '—';
	$: title = parsed && showAbsoluteOnHover ? parsed.toLocaleString('zh-CN') : undefined;
</script>

<time datetime={parsed ? parsed.toISOString() : ''} {title}>{label}</time>
