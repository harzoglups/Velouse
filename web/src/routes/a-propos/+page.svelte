<svelte:head><title>À propos — Velouse</title></svelte:head>

<article class="card prose-sm max-w-3xl space-y-4 leading-relaxed">
	<h1 class="text-2xl font-bold tracking-tight">À propos de Velouse</h1>
	<p>
		Velouse répond à une question simple : <strong>vais-je trouver un vélo VélôToulouse au départ, et une place
		à l’arrivée ?</strong> L’application officielle montre l’état des stations en direct ; Velouse s’intéresse à
		leur historique pour estimer vos chances selon l’heure, le jour et la période.
	</p>

	<h2 class="pt-2 text-lg font-semibold">Comment c’est calculé</h2>
	<ul class="list-disc space-y-1 pl-5">
		<li>L’état de toutes les stations est relevé <strong>chaque minute</strong> depuis le flux ouvert VélôToulouse.</li>
		<li>
			Pour un créneau, le pourcentage affiché est la part du temps où la station (ou au moins une des stations
			choisies) offrait ce que vous cherchez : un vélo — ou au moins 2, 3… — ou une place libre.
		</li>
		<li>
			Pour un trajet, on vérifie à la fois un vélo au départ et une place à l’arrivée, <em>durée du trajet</em>
			plus tard.
		</li>
		<li>
			L’historique antérieur à décembre 2026 provient d’une archive relevée toutes les 12 à 16 minutes, sans
			distinction mécanique / électrique : les vidages très brefs y sont sous-estimés.
		</li>
		<li>Les minutes sans relevé (panne, maintenance) sont simplement ignorées.</li>
	</ul>

	<h2 class="pt-2 text-lg font-semibold">Sources et licences</h2>
	<ul class="list-disc space-y-1 pl-5">
		<li>Flux GBFS VélôToulouse — JCDecaux, Licence Ouverte.</li>
		<li>
			<a class="underline" href="https://toulouse-metropole.opendatasoft.com/explore/dataset/velotoulouse-vls-gbfs/"
				>Toulouse Métropole – open data</a
			> — ODbL. Les données dérivées publiées par Velouse sont sous ODbL.
		</li>
		<li>
			Historique 2023–2026 : <a class="underline" href="https://github.com/MaxHalford/bike-sharing-history"
				>bike-sharing-history</a
			> de Max Halford (MIT). Merci !
		</li>
		<li>Fond de carte : © contributeurs OpenStreetMap (ODbL), tuiles Protomaps.</li>
	</ul>

	<h2 class="pt-2 text-lg font-semibold">Le projet</h2>
	<p>
		Velouse est gratuit, sans publicité, sans compte et sans traceur. Votre trajet n’est mémorisé que dans votre
		navigateur. Le code est libre (MIT) :
		<a class="underline" href="https://github.com/harzoglups/Velouse">github.com/harzoglups/Velouse</a>.
	</p>

	<h2 class="pt-2 text-lg font-semibold">Mesure d’audience</h2>
	<p>
		Pour savoir si le site est utile, Velouse compte anonymement ses visites : <strong>aucun cookie, aucun
		identifiant, aucune adresse IP conservée</strong>. Seuls des totaux par jour sont gardés (pages vues, trajets
		calculés, type d’appareil, site d’origine…). Les visiteurs d’une même journée sont distingués par une empreinte
		chiffrée renouvelée chaque jour puis effacée : il est impossible de reconnaître quelqu’un d’un jour à
		l’autre. Ce que vous tapez dans les recherches n’est jamais enregistré.
	</p>
	<p>
		Si votre navigateur demande à ne pas être suivi (option « Do Not Track » ou « Global Privacy Control »), rien
		n’est compté.
	</p>
	<p class="text-sm text-stone-500">
		Velouse n’est affilié ni à Tisséo, ni à Toulouse Métropole, ni à JCDecaux.
	</p>
</article>
