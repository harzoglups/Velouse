<script lang="ts">
	// Ranked values: one hue, magnitude by bar length, value + share as text.
	interface Item {
		key: string;
		n: number;
	}
	let { items, label = (k: string) => k, limit = 8, empty = 'Pas encore de données' }: {
		items: Item[];
		label?: (k: string) => string;
		limit?: number;
		empty?: string;
	} = $props();
	let showAll = $state(false);
	const total = $derived(items.reduce((a, i) => a + i.n, 0));
	const max = $derived(Math.max(1, ...items.map((i) => i.n)));
	const shown = $derived(showAll ? items : items.slice(0, limit));
</script>

{#if !items.length}
	<p class="text-sm text-stone-500">{empty}</p>
{:else}
	<ul class="space-y-1.5">
		{#each shown as it (it.key)}
			<li class="text-sm" title="{label(it.key)} : {it.n.toLocaleString('fr-FR')}">
				<div class="mb-0.5 flex justify-between gap-3">
					<span class="truncate">{label(it.key)}</span>
					<span class="shrink-0 tabular-nums text-stone-600 dark:text-stone-300"
						>{it.n.toLocaleString('fr-FR')} <span class="text-stone-500">· {Math.round((it.n / total) * 100)} %</span></span
					>
				</div>
				<div class="h-1.5 rounded bg-stone-100 dark:bg-stone-800">
					<div class="h-1.5 rounded" style="width: {(it.n / max) * 100}%; background: var(--c-primary)"></div>
				</div>
			</li>
		{/each}
	</ul>
	{#if items.length > limit}
		<button type="button" class="mt-2 text-xs text-brand-700 underline dark:text-brand-100" onclick={() => (showAll = !showAll)}
			>{showAll ? 'Moins' : `Voir les ${items.length}`}</button
		>
	{/if}
{/if}
