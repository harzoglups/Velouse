<script lang="ts">
	interface Props {
		label: string;
		value: string; // "HH:MM-HH:MM"
		id: string;
	}
	let { label, value = $bindable(), id }: Props = $props();

	const parts = $derived(value.split('-'));
	function set(i: 0 | 1, v: string) {
		if (!/^\d\d:\d\d$/.test(v)) return;
		const p = [...parts];
		p[i] = v;
		if (p[0] < p[1]) value = `${p[0]}-${p[1]}`;
	}
</script>

<fieldset>
	<legend class="label">{label}</legend>
	<div class="flex items-center gap-2">
		<input
			id="{id}-from"
			class="input tabular-nums"
			type="time"
			step="900"
			value={parts[0]}
			onchange={(e) => set(0, e.currentTarget.value)}
			aria-label="{label} : début"
		/>
		<span class="text-stone-400">→</span>
		<input
			id="{id}-to"
			class="input tabular-nums"
			type="time"
			step="900"
			value={parts[1]}
			onchange={(e) => set(1, e.currentTarget.value)}
			aria-label="{label} : fin"
		/>
	</div>
</fieldset>
