<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';

	import { authStore } from '$lib/stores/auth';

	let username = '';
	let password = '';
	let submitError: string | null = null;

	function safeNextPath(value: string | null): string {
		if (!value || !value.startsWith('/') || value.startsWith('//')) {
			return '/issues';
		}
		return value;
	}

	$: nextPath = safeNextPath($page.url.searchParams.get('next'));

	async function loginWithSystemUser() {
		submitError = null;
		try {
			await authStore.login(username, password);
			await goto(nextPath, { replaceState: true });
		} catch (error) {
			submitError = error instanceof Error ? error.message : '系统用户登录失败';
		}
	}

	function loginWithGoogle() {
		window.location.assign(`/auth/login?next=${encodeURIComponent(nextPath)}`);
	}
</script>

<svelte:head>
	<title>登录 | DiagBot</title>
</svelte:head>

<div class="auth-screen">
	<section class="auth-card auth-card-wide">
		<div class="stack tight">
			<div class="eyebrow">访问控制</div>
			<h2 class="page-title">登录 DiagBot</h2>
			<p class="page-copy">
				现在支持两种入口：系统用户账号密码，或已被授权的 Google Workspace 机构账号。未登录用户不会再直接看到操作界面。
			</p>
		</div>

		{#if !$authStore.ready || $authStore.loading}
			<p class="subtle">正在加载可用的登录方式…</p>
		{:else}
			<div class="login-grid">
				<section class="card stack">
					<header class="card-head">
						<div>
							<h3 class="card-title">系统用户</h3>
							<p class="card-sub">适合本地调试、运维账号或不走 Google 的内部访问</p>
						</div>
					</header>

					{#if $authStore.providers.system}
						<label class="field">
							<span class="label">用户名</span>
							<input class="input" bind:value={username} autocomplete="username" />
						</label>
						<label class="field">
							<span class="label">密码</span>
							<input class="input" type="password" bind:value={password} autocomplete="current-password" />
						</label>
						<button class="button" type="button" disabled={!username || !password || $authStore.loading} on:click={loginWithSystemUser}>
							系统用户登录
						</button>
					{:else}
						<p class="subtle">当前环境没有启用系统用户密码登录。</p>
					{/if}
				</section>

				<section class="card stack">
					<header class="card-head">
						<div>
							<h3 class="card-title">Google Workspace</h3>
							<p class="card-sub">适合机构成员登录，登录后仍按 DiagBot 授权矩阵控制可见范围</p>
						</div>
					</header>

					{#if $authStore.providers.google}
						<button class="button secondary" type="button" on:click={loginWithGoogle}>
							使用 Google 机构账号登录
						</button>
					{:else}
						<p class="subtle">当前环境没有启用 Google Workspace 登录。</p>
					{/if}
				</section>
			</div>
		{/if}

		{#if submitError}
			<div class="banner error" role="alert">{submitError}</div>
		{:else if $authStore.error}
			<div class="banner error" role="alert">{$authStore.error}</div>
		{/if}
	</section>
</div>
