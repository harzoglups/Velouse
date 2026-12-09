<script lang="ts">
	// Daily series on one shared axis (same unit), with a crosshair tooltip.
	interface Series {
		name: string;
		color: string; // CSS color, theme-aware variable
		values: number[];
	}
	let { days, series, height = 200 }: { days: string[]; series: Series[]; height?: number } = $props();

	const W = 640;
	const pad = { top: 12, right: 12, bottom: 24, left: 36 };
	const innerW = W - pad.left - pad.right;
	const innerH = $derived(height - pad.top - pad.bottom);
	const max = $derived(Math.max(1, ...series.flatMap((s) => s.values)));
	const niceMax = $derived.by(() => {
		const p = 10 ** Math.floor(Math.log10(max));
		return Math.ceil(max / p) * p;
	});
	const x = (i: number) => pad.left + (days.length <= 1 ? innerW / 2 : (i * innerW) / (days.length - 1));
	const y = (v: number) => pad.top + innerH - (v / niceMax) * innerH;
	const ticks = $derived([...new Set([0, 0.25, 0.5, 0.75, 1].map((f) => Math.round(f * niceMax)))]);
	const path = (vals: number[]) => vals.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join('');
	const fmtDay = (d: string) => new Date(d + 'T12:00:00').toLocaleDateString('fr-FR', { day: 'numeric', month: 'short' });
	const labelIdx = $derived([...new Set(days.length <= 1 ? [0] : [0, Math.floor((days.length - 1) / 2), days.length - 1])]);

	let hover = $state<number | null>(null);
	let svg: SVGSVGElement;
	function onmove(e: PointerEvent) {
		const r = svg.getBoundingClientRect();
		const px = ((e.clientX - r.left) / r.width) * W;
		const i = Math.round(((px - pad.left) / innerW) * (days.length - 1));
		hover = Math.max(0, Math.min(days.length - 1, i));
	}
</script>

<div class="relative">
	{#if series.length > 1}
		<div class="mb-2 flex flex-wrap gap-4 text-xs text-stone-600 dark:text-stone-300">
			{#each series as s (s.name)}
				<span class="flex items-center gap-1.5"><i class="h-0.5 w-4 rounded" style="background:{s.color}"></i>{s.name}</span>
			{/each}
		</div>
	{/if}
	<svg
		bind:this={svg}
		viewBox="0 0 {W} {height}"
		class="w-full touch-none"
		role="img"
		aria-label={series.map((s) => s.name).join(', ')}
		onpointermove={onmove}
		onpointerleave={() => (hover = null)}
	>
		{#each ticks as t (t)}
			<line x1={pad.left} x2={W - pad.right} y1={y(t)} y2={y(t)} class="stroke-stone-200 dark:stroke-stone-800" stroke-width="1" />
			<text x={pad.left - 6} y={y(t) + 4} text-anchor="end" class="fill-stone-500 text-[10px]">{t.toLocaleString('fr-FR')}</text>
		{/each}
		{#each labelIdx as i (i)}
			<text x={x(i)} y={height - 6} text-anchor={i === 0 ? 'start' : i === days.length - 1 ? 'end' : 'middle'} class="fill-stone-500 text-[10px]"
				>{fmtDay(days[i])}</text
			>
		{/each}
		{#each series as s (s.name)}
			<path d={path(s.values)} fill="none" stroke={s.color} stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
		{/each}
		{#if hover !== null}
			<line x1={x(hover)} x2={x(hover)} y1={pad.top} y2={pad.top + innerH} class="stroke-stone-400" stroke-width="1" stroke-dasharray="3 3" />
			{#each series as s (s.name)}
				<circle cx={x(hover)} cy={y(s.values[hover])} r="4" fill={s.color} class="stroke-white dark:stroke-stone-900" stroke-width="2" />
			{/each}
		{/if}
	</svg>
	{#if hover !== null}
		<div
			class="pointer-events-none absolute top-6 rounded-lg border border-stone-200 bg-white px-2.5 py-1.5 text-xs shadow-md dark:border-stone-700 dark:bg-stone-900"
			style="left: {Math.min(75, (x(hover) / W) * 100)}%"
		>
			<div class="font-medium">{fmtDay(days[hover])}</div>
			{#each series as s (s.name)}
				<div class="flex items-center gap-1.5"><i class="size-2 rounded-full" style="background:{s.color}"></i>{s.name} : <b>{s.values[hover].toLocaleString('fr-FR')}</b></div>
			{/each}
		</div>
	{/if}
</div>
