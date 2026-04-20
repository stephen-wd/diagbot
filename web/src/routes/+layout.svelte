<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { onMount } from 'svelte';

	import '$lib/../app.css';

	import SidebarNav from '$lib/components/SidebarNav.svelte';
	import { authStore } from '$lib/stores/auth';

	const items = [
		{ href: '/issues', label: 'Issues', icon: 'issue' as const },
		{ href: '/operations', label: '运营概览', icon: 'dashboard' as const },
		{ href: '/approvals', label: '审批', icon: 'approval' as const },
		{ href: '/playground', label: 'Parser 调试', icon: 'play' as const },
		{ href: '/settings', label: '配置', icon: 'settings' as const }
	];

	let redirectTarget = '';

	onMount(() => {
		void authStore.load();
	});

	function safeNextPath(value: string | null): string {
		if (!value || !value.startsWith('/') || value.startsWith('//')) {
			return '/issues';
		}
		return value;
	}

	async function logout() {
		await authStore.logout();
		await goto('/login', { replaceState: true });
	}

	$: pathname = $page.url.pathname;
	$: search = $page.url.search;
	$: currentPath = `${pathname}${search}`;
	$: isLoginRoute = pathname === '/login';
	$: {
		let desired = '';
		if ($authStore.ready && !$authStore.loading) {
			if (!$authStore.authenticated && !isLoginRoute) {
				desired = `/login?next=${encodeURIComponent(currentPath)}`;
			} else if ($authStore.authenticated && isLoginRoute) {
				desired = safeNextPath($page.url.searchParams.get('next'));
			}
		}
		if (desired && desired !== currentPath && desired !== redirectTarget) {
			redirectTarget = desired;
			void goto(desired, { replaceState: true }).finally(() => {
				redirectTarget = '';
			});
		}
	}
</script>

<svelte:head>
	<title>DiagBot</title>
	<meta
		name="description"
		content="DiagBot 自动化 issue 分析与证据搜集服务的结果查看页。"
	/>
</svelte:head>

{#if isLoginRoute}
	<slot />
{:else if !$authStore.ready || $authStore.loading}
	<div class="auth-screen">
		<section class="auth-card">
			<h2 class="page-title">正在检查登录状态</h2>
			<p class="page-copy">DiagBot 会先确认你的会话是否有效，再加载操作界面。</p>
		</section>
	</div>
{:else if !$authStore.authenticated}
	<div class="auth-screen">
		<section class="auth-card">
			<h2 class="page-title">需要登录</h2>
			<p class="page-copy">
				未认证用户不能直接浏览 DiagBot 的操作界面。正在跳转到登录页。
			</p>
			{#if $authStore.error}
				<div class="banner error" role="alert">{$authStore.error}</div>
			{/if}
		</section>
	</div>
{:else}
	<div class="shell">
		<aside class="sidebar">
			<div class="brand">
				<h1 class="brand-title">DiagBot</h1>
				<p class="brand-copy">GitHub issue 的证据与分析</p>
			</div>

			<SidebarNav {items} />

			<div class="sidebar-session">
				<div class="eyebrow">已登录用户</div>
				<div class="session-user">{$authStore.username}</div>
				<button class="button ghost" type="button" on:click={logout}>退出登录</button>
			</div>
		</aside>

		<main class="main">
			<slot />
		</main>
	</div>
{/if}
