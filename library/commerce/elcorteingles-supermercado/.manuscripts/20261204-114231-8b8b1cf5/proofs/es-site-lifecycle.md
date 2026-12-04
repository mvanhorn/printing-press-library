# elcorteingles.es (Spain) live check

Sandbox: separate config profile (ELCORTEINGLES_SUPERMERCADO_CONFIG) with ELCORTEINGLES_SUPERMERCADO_BASE_URL=https://www.elcorteingles.es; cookies imported with `auth login --chrome` (51 cookies, .elcorteingles.es). Operator-approved writes on the operator's own account; checkout never touched.

| Command | Result |
|---|---|
| products search "leche entera" | exit 0, 24 products, EUR prices and unit prices |
| products match "2 kg naranjas; 6 huevos; 12 leche entera; 3 limones; 4 yogures naturales" | exit 0; 3 kg bag -> 1; 12-egg box -> 1; milk packs of 6 -> 2 packs; yogurt pack 8 -> 1 |
| cart add-list "6 huevos; leche entera" | exit 0, 2 written |
| cart check | exit 0, 2 lines ok, first slot and free-shipping threshold (EUR 120) reported |
| cart clear --yes | exit 0, 2 removed; cart back to 0 lines |
| lists create --list-name "Prueba CLI" | exit 0 (list scope `supermarket`, from the site's own JS scope enum) |
| lists add-text "Prueba CLI" "leche entera; 3 limones" | exit 0, 2 written; lists get shows both |
| lists to-cart "Prueba CLI" --dry-run | exit 0, 2 planned |
| lists remove (x2) | exit 0; list back to 0 items |
| lists delete <list-id> | exit 5: HTTP 409 "Cannot delete the default favorite list" (only list on the account becomes default) |
| lists rename "Prueba CLI" "Lista de la compra" | exit 0; account left with one empty default list |

Findings fixed from this run: sponsored retail-media slots parsed as products (now skipped); pack-sold items (packingUnits) and count/weight packages converted from item counts; Spanish plural stemming; ranking penalty for unrequested descriptive words.
