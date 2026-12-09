<script lang="ts">
	// Page views by hour of day (24 bars, one hue).
	let { items }: { items: { key: string; n: number }[] } = $props();
	const byHour = $derived(Array.from({ length: 24 }, (_, h) => items.find((i) => +i.key === h)?.n ?? 0));
	const max = $derived(Math.max(1, ...byHour));
	let hover = $state<number | null>(null);
</script>

<div class="relative">
	<div class="flex h-32 items-end gap-[2px]" role="img" aria-label="Pages vues par heure">
		{#each byHour as n, h (h)}
			<div
				class="flex-1 rounded-t"
				style="height: {Math.max(2, (n / max) * 100)}%; background: var(--c-primary); opacity: {hover === null || hover === h ? 1 : 0.45}"
				onpointerenter={() => (hover = h)}
				onpointerleave={() => (hover = null)}
				role="presentation"
			></div>
		{/each}
	</div>
	<div class="mt-1 flex justify-between text-[10px] text-stone-500">
		<span>0 h</span><span>6 h</span><span>12 h</span><span>18 h</span><span>23 h</span>
	</div>
	{#if hover !== null}
		<div class="absolute top-0 right-0 rounded-lg border border-stone-200 bg-white px-2 py-1 text-xs shadow dark:border-stone-700 dark:bg-stone-900">
			{hover} h – {hover + 1} h : <b>{byHour[hover].toLocaleString('fr-FR')}</b> pages vues
		</div>
	{/if}
</div>
