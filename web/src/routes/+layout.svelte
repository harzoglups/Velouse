<script lang="ts">
	import '../app.css';
	import { page } from '$app/state';
	import { afterNavigate } from '$app/navigation';
	import { pageview } from '#lib/track.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	// text for crawlers inserted by the server (seo.go), useless once the app runs
	document.getElementById('seo')?.remove();

	afterNavigate(({ to }) => {
		if (to) pageview(to.url.pathname);
	});

	const links = [
		{ href: '/', label: 'Mon trajet' },
		{ href: '/carte', label: 'Carte' },
		{ href: '/a-propos', label: 'À propos' }
	];
	const active = (href: string) =>
		href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href);
</script>

<div class="flex min-h-dvh flex-col">
	<header
		class="sticky top-0 z-30 border-b border-stone-200 bg-white/90 backdrop-blur dark:border-stone-800 dark:bg-stone-950/90"
	>
		<div class="mx-auto flex h-14 max-w-5xl items-center gap-3 px-4">
			<a href="/" class="flex items-center gap-2 font-semibold tracking-tight">
				<img src="/icon.svg" alt="" class="size-7" />
				<span class="text-lg">Velouse</span>
			</a>
			<nav class="ml-auto flex gap-1 text-sm" aria-label="Navigation principale">
				{#each links as l (l.href)}
					<a
						href={l.href}
						class="rounded-lg px-2.5 py-1.5 font-medium transition {active(l.href)
							? 'bg-brand-50 text-brand-700 dark:bg-brand-700/20 dark:text-brand-100'
							: 'text-stone-600 hover:bg-stone-100 dark:text-stone-400 dark:hover:bg-stone-800'}"
						aria-current={active(l.href) ? 'page' : undefined}>{l.label}</a
					>
				{/each}
			</nav>
		</div>
	</header>

	<main class="mx-auto w-full max-w-5xl flex-1 px-4 py-5 sm:py-8">
		{@render children()}
	</main>

	<footer class="border-t border-stone-200 py-6 text-xs text-stone-500 dark:border-stone-800">
		<div class="mx-auto max-w-5xl px-4">
			Données : VélôToulouse (JCDecaux, Licence Ouverte), Toulouse Métropole (ODbL), historique
			<a class="underline" href="https://github.com/MaxHalford/bike-sharing-history">bike-sharing-history</a>.
			Carte © OpenStreetMap, Protomaps. Projet libre, non affilié à Tisséo, Toulouse Métropole ou JCDecaux —
			<a class="underline" href="https://github.com/harzoglups/velouse">code source</a>.
		</div>
	</footer>
</div>
