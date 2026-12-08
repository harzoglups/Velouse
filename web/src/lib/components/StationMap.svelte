<script lang="ts">
	import { onMount } from 'svelte';
	import type { Map as MLMap, GeoJSONSource, MapMouseEvent, MapLayerMouseEvent } from 'maplibre-gl';
	import type { Station } from '#lib/api.ts';

	interface Props {
		stations: Station[];
		dep?: string[];
		arr?: string[];
		onpick?: (id: string) => void;
		marker?: { lon: number; lat: number } | null; // a searched place
		class?: string;
	}
	let { stations, dep = [], arr = [], onpick, marker = null, class: klass = 'h-80' }: Props = $props();

	let ml: typeof import('maplibre-gl') | undefined;
	let placeMarker: import('maplibre-gl').Marker | undefined;

	let container: HTMLDivElement;
	let map: MLMap | undefined = $state();
	let failed = $state('');

	function features() {
		return {
			type: 'FeatureCollection' as const,
			features: stations.map((s) => ({
				type: 'Feature' as const,
				geometry: { type: 'Point' as const, coordinates: [s.lon, s.lat] },
				properties: {
					id: s.id,
					name: s.name,
					bikes: s.live ? s.live.mech + s.live.elec : -1,
					elec: s.live?.elec ?? 0,
					docks: s.live?.docks ?? 0,
					open: !!s.live?.renting,
					role: dep.includes(s.id) ? 1 : arr.includes(s.id) ? 2 : 0
				}
			}))
		};
	}

	onMount(() => {
		let destroyed = false;
		(async () => {
			try {
				const [maplibregl, { Protocol }, basemaps, , worker] = await Promise.all([
					import('maplibre-gl'),
					import('pmtiles'),
					import('@protomaps/basemaps'),
					import('maplibre-gl/dist/maplibre-gl.css'),
					// the worker must be served as a file of its own with Vite
					import('maplibre-gl/dist/maplibre-gl-worker.mjs?url')
				]);
				if (destroyed) return;
				ml = maplibregl;
				maplibregl.setWorkerUrl(worker.default);
				const protocol = new Protocol();
				maplibregl.addProtocol('pmtiles', protocol.tile);
				const origin = location.origin;
				const dark = matchMedia('(prefers-color-scheme: dark)').matches;
				const flavor = dark ? 'dark' : 'light';
				const m = new maplibregl.Map({
					container,
					center: [1.444, 43.604],
					zoom: 12.3,
					minZoom: 10,
					maxZoom: 18,
					maxBounds: [
						[1.2, 43.45],
						[1.7, 43.78]
					],
					attributionControl: { compact: true },
					style: {
						version: 8,
						glyphs: `${origin}/tiles/fonts/{fontstack}/{range}.pbf`,
						sprite: `${origin}/tiles/sprites/${flavor}`,
						sources: {
							protomaps: {
								type: 'vector',
								url: `pmtiles://${origin}/tiles/toulouse.pmtiles`,
								attribution: '© <a href="https://openstreetmap.org/copyright">OpenStreetMap</a>, Protomaps'
							}
						},
						layers: basemaps.layers('protomaps', basemaps.namedFlavor(flavor), { lang: 'fr' })
					}
				});
				m.addControl(new maplibregl.NavigationControl({ showCompass: false }), 'top-right');
				m.addControl(
					new maplibregl.GeolocateControl({ positionOptions: { enableHighAccuracy: true } }),
					'top-right'
				);
				m.on('load', () => {
					m.addSource('stations', { type: 'geojson', data: features() });
					m.addLayer({
						id: 'stations',
						type: 'circle',
						source: 'stations',
						paint: {
							'circle-radius': ['interpolate', ['linear'], ['zoom'], 11, 3.5, 14, 7, 17, 12],
							'circle-color': [
								'case',
								['!', ['get', 'open']], '#a8a29e',
								['==', ['get', 'bikes'], 0], '#dc2626',
								['<=', ['get', 'bikes'], 2], '#f59e0b',
								'#16a34a'
							],
							'circle-stroke-width': ['match', ['get', 'role'], 0, 1.5, 4],
							'circle-stroke-color': ['match', ['get', 'role'], 1, '#2563eb', 2, '#ea580c', '#ffffff']
						}
					});
					// generous hit area: dots are small, fingers are not
					m.on('click', (e: MapMouseEvent) => {
						const r = 12;
						const { x, y } = e.point;
						const hits = m.queryRenderedFeatures(
							[
								[x - r, y - r],
								[x + r, y + r]
							],
							{ layers: ['stations'] }
						);
						if (!hits.length) return;
						const near = hits
							.map((f) => {
								const [lon, lat] = (f.geometry as { coordinates: [number, number] }).coordinates;
								const p = m.project([lon, lat]);
								return { id: String(f.properties?.id), d: (p.x - x) ** 2 + (p.y - y) ** 2 };
							})
							.sort((a, b) => a.d - b.d)[0];
						onpick?.(near.id);
					});
					// hover tooltip (mouse only): name and live state
					const tip = new maplibregl.Popup({
						closeButton: false,
						closeOnClick: false,
						offset: 10,
						className: 'velouse-tip'
					});
					m.on('mousemove', 'stations', (e: MapLayerMouseEvent) => {
						const f = e.features?.[0];
						if (!f) return;
						m.getCanvas().style.cursor = 'pointer';
						const p = f.properties as { name: string; bikes: number; elec: number; docks: number; open: boolean };
						const el = document.createElement('div');
						const name = document.createElement('strong');
						name.textContent = p.name;
						const state = document.createElement('div');
						state.textContent = !p.open
							? 'Station fermée'
							: p.bikes < 0
								? 'État inconnu'
								: `${p.bikes} vélo${p.bikes > 1 ? 's' : ''} (${p.elec} élec.) · ${p.docks} place${p.docks > 1 ? 's' : ''}`;
						el.append(name, state);
						tip.setLngLat((f.geometry as unknown as { coordinates: [number, number] }).coordinates).setDOMContent(el).addTo(m);
					});
					m.on('mouseleave', 'stations', () => {
						m.getCanvas().style.cursor = '';
						tip.remove();
					});
					map = m;
					if (pending) frame(m, pending, false);
				});
			} catch (e) {
				failed = 'La carte ne peut pas être affichée.';
				console.error(e);
			}
		})();
		return () => {
			destroyed = true;
			map?.remove();
		};
	});

	// Refresh markers when stations or the selection change.
	$effect(() => {
		const data = features();
		(map?.getSource('stations') as GeoJSONSource | undefined)?.setData(data);
	});

	// Searched place marker.
	$effect(() => {
		const m = map;
		placeMarker?.remove();
		placeMarker = undefined;
		if (!m || !ml || !marker) return;
		placeMarker = new ml.Marker({ color: '#0f766e' }).setLngLat([marker.lon, marker.lat]).addTo(m);
	});

	/** Centre the map on a point. */
	let pending: { lon: number; lat: number }[] | undefined;

	// Frame some points (one point: centre on it). Applied once the map is
	// ready if called early.
	export function show(points: { lon: number; lat: number }[]) {
		if (!points.length) return;
		if (!map) {
			pending = points;
			return;
		}
		frame(map, points, true);
	}

	function frame(m: MLMap, points: { lon: number; lat: number }[], animate: boolean) {
		if (points.length === 1) {
			const c: [number, number] = [points[0].lon, points[0].lat];
			if (animate) m.flyTo({ center: c, zoom: 16 });
			else m.jumpTo({ center: c, zoom: 16 });
			return;
		}
		const lons = points.map((p) => p.lon);
		const lats = points.map((p) => p.lat);
		m.fitBounds(
			[
				[Math.min(...lons), Math.min(...lats)],
				[Math.max(...lons), Math.max(...lats)]
			],
			{ padding: 70, maxZoom: 16, animate }
		);
	}

	// Kept for the map page.
	export function flyTo(lon: number, lat: number, zoom = 15.5) {
		if (map) map.flyTo({ center: [lon, lat], zoom });
		else pending = [{ lon, lat }];
	}

	/** Centre the map on some stations. */
	export function focus(ids: string[]) {
		const pts = stations.filter((s) => ids.includes(s.id));
		if (!map || !pts.length) return;
		if (pts.length === 1) {
			map.flyTo({ center: [pts[0].lon, pts[0].lat], zoom: 15 });
			return;
		}
		const lons = pts.map((p) => p.lon);
		const lats = pts.map((p) => p.lat);
		map.fitBounds(
			[
				[Math.min(...lons), Math.min(...lats)],
				[Math.max(...lons), Math.max(...lats)]
			],
			{ padding: 60, maxZoom: 15 }
		);
	}
</script>

<div class="relative overflow-hidden rounded-2xl border border-stone-200 dark:border-stone-800 {klass}">
	<!-- inline style: maplibre-gl.css (loaded later) sets position: relative on the map -->
	<div bind:this={container} style="position: absolute; inset: 0"></div>
	{#if failed}
		<p class="absolute inset-0 grid place-items-center p-4 text-sm text-stone-500">{failed}</p>
	{:else if !map}
		<p class="absolute inset-0 grid place-items-center text-sm text-stone-500">Chargement de la carte…</p>
	{/if}
	<div
		class="pointer-events-none absolute bottom-2 left-2 flex gap-2 rounded-lg bg-white/90 px-2 py-1 text-[11px] text-stone-600 shadow dark:bg-stone-900/90 dark:text-stone-300"
	>
		<span class="flex items-center gap-1"><i class="size-2 rounded-full bg-[#16a34a]"></i>3+ vélos</span>
		<span class="flex items-center gap-1"><i class="size-2 rounded-full bg-[#f59e0b]"></i>1–2</span>
		<span class="flex items-center gap-1"><i class="size-2 rounded-full bg-[#dc2626]"></i>vide</span>
		<span class="flex items-center gap-1"><i class="size-2 rounded-full bg-[#a8a29e]"></i>fermée</span>
	</div>
</div>
