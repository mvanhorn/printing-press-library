# lists add-text lifecycle (live)

Sandbox: disposable HOME (empty local ledger) with the operator-approved session injected via config override; writes go to the account default shopping list / cart, which started empty and is returned to empty. Checkout never touched.

$ elcorteingles-supermercado-pp-cli lists add-text default leite meio gordo; 2 iogurtes naturais --json
exit=0
```
{
  "action": "list add",
  "dry_run": false,
  "results": [
    {
      "line": "leite meio gordo",
      "query": "leite meio gordo",
      "status": "matched",
      "qty": 1,
      "best": {
        "id": "B052020616600043",
        "description": "Leite Meio Gordo embalagem 1 L - Mimosa",
        "brand": "mimosa",
        "price": 0.9,
        "sale_price": 0.9,
        "unit_price": 0.9,
        "unit": "Litro",
        "on_promo": false,
        "sale_type": "SALE_TYPE_UNIT",
        "min_qty": 1,
        "max_qty": 999,
        "step_qty": 1,
        "sales_reference": "052020616600043",
        "url": "/supermercado/B052020616600043-mimosa-leite-meio-gordo-embalagem-1-l/"
      },
      "candidates": [
        {
          "product": {
            "id": "B052020616600043",
            "description": "Leite Meio Gordo embalagem 1 L - Mimosa",
            "brand": "mimosa",
      
```

$ elcorteingles-supermercado-pp-cli lists get default --json --select categories.products.description
exit=3
```
{"code":3,"error":"GET /api/food-firefly/get-list/default/supermarketPortugal returned HTTP 404: {\"status\":404,\"message\":\"Invalid response at getList: default\"}\nhint: resource not found. Run the 'list' command to see available items"}
Error: GET /api/food-firefly/get-list/default/supermarketPortugal returned HTTP 404: {"status":404,"message":"Invalid response at getList: default"}
hint: resource not found. Run the 'list' command to see available items
```

$ elcorteingles-supermercado-pp-cli lists remove default leite meio gordo
exit=0
```
{
  "dry_run": false,
  "list": "Lista de compras",
  "removed": {
    "item_id": "<id>",
    "sales_reference": "052020616600043",
    "name": "Leite Meio Gordo embalagem 1 L - Mimosa",
    "category": "Leite UHT",
    "qty": 1,
    "price": 0.9,
    "unit_price": "0,90 € / Litro",
    "available": true,
    "out_of_stock": false,
    "url": "052020616600043-leite-meio-gordo-embalagem-1-l"
  }
}
```

$ elcorteingles-supermercado-pp-cli lists remove default iogurte
exit=0
```
{
  "dry_run": false,
  "list": "Lista de compras",
  "removed": {
    "item_id": "<id>",
    "sales_reference": "052018820203109",
    "name": "Iogurte Grego Natural embalagem 900 g - Danone Oikos",
    "category": "Iogurte grego",
    "qty": 1,
    "price": 4.79,
    "unit_price": "5,32 € / Kilo",
    "available": true,
    "out_of_stock": false,
    "url": "052018820203109-iogurte-grego-natural-embalagem-900-g"
  }
}
```

$ elcorteingles-supermercado-pp-cli lists get default --json --select categories.products.description
exit=3
```
{"code":3,"error":"GET /api/food-firefly/get-list/default/supermarketPortugal returned HTTP 404: {\"status\":404,\"message\":\"Invalid response at getList: default\"}\nhint: resource not found. Run the 'list' command to see available items"}
Error: GET /api/food-firefly/get-list/default/supermarketPortugal returned HTTP 404: {"status":404,"message":"Invalid response at getList: default"}
hint: resource not found. Run the 'list' command to see available items
```

Cleanup: both added items removed; list back to 0 items.



Note: `lists get default` exited 3 above: the generated `lists get` takes the list UUID; the "default" alias belongs to the hand-built list commands. Verification re-run reading by UUID (redacted as <list-id>):

$ elcorteingles-supermercado-pp-cli lists add-text default "leite meio gordo; 2 iogurtes naturais" --json
exit=0

$ elcorteingles-supermercado-pp-cli lists get <list-id> --json
exit=0 items: Iogurte Grego Natural embalagem 900 g ; Leite Meio Gordo embalagem 1 L 

$ elcorteingles-supermercado-pp-cli lists remove default "leite meio gordo"
exit=0

$ elcorteingles-supermercado-pp-cli lists remove default iogurte
exit=0

$ elcorteingles-supermercado-pp-cli lists get <list-id> --json
exit=0 items: (none)

Cleanup: list back to 0 items.
