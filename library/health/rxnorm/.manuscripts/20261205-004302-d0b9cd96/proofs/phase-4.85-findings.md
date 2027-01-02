# Phase 4.85 output review

status: WARN (4 findings), all fixed in-place:
- card/class-overlap reported classes reached only through combination products (Caduet -> calcium channel blockers; VA CV400). fetchClasses now drops memberships whose minConcept is a different multi-ingredient concept; --include-combinations opts back in.
- card clinical/branded drugs now sorted single-ingredient first, then by name.
- card adds a note for ingredient/brand input explaining NDCs and generic attach to product concepts.
- class-overlap classifies product inputs through their single ingredient.
