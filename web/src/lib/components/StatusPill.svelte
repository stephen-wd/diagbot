<script lang="ts">
	export let value = 'pending';
</script>

<span class={`status-pill ${value}`}>{value.replaceAll('_', ' ')}</span>
