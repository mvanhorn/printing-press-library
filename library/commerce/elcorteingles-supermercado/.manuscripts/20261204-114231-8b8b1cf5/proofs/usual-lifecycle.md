# usual lifecycle (live)

Sandbox: disposable HOME (empty local ledger) with the operator-approved session injected via config override; writes go to the account default shopping list / cart, which started empty and is returned to empty. Checkout never touched.

$ elcorteingles-supermercado-pp-cli cart add-list azeite; leite meio gordo --json
exit=0
```
{
  "action": "cart add",
  "dry_run": false,
  "results": [
    {
      "line": "azeite",
      "query": "azeite",
      "status": "matched",
      "qty": 1,
      "best": {
        "id": "B052018045800192",
        "description": "Azeite Virgem Extra garrafa 1 L - El Corte Inglés",
        "brand": "el corte inglés",
        "price": 5.2,
        "sale_price": 5.2,
        "unit_price": 5.2,
        "unit": "Litro",
        "on_promo": false,
        "sale_type": "SALE_TYPE_UNIT",
        "min_qty": 1,
        "max_qty": 999,
        "step_qty": 1,
        "sales_reference": "052018045800192",
        "url": "/supermercado/B052018045800192-el-corte-ingles-azeite-virgem-extra-garrafa-1-l/"
      },
      "candidates": [
        {
          "product": {
            "id": "B052018045800192",
            "description": "Azeite Virgem Extra garrafa 1 L - El Corte Inglés",
            "brand
```

$ elcorteingles-supermercado-pp-cli cart clear --yes --json
exit=0
```
{
  "dry_run": false,
  "lines": 2,
  "removed": 2
}
```

$ elcorteingles-supermercado-pp-cli usual --json
exit=0
```
[
  {
    "product_id": "B052020616600043",
    "description": "Leite Meio Gordo embalagem 1 L - Mimosa",
    "times": 3,
    "avg_qty": 1.33,
    "last_added": "2026-12-04T12:43:29Z",
    "score": 3
  },
  {
    "product_id": "B052018045800192",
    "description": "Azeite Virgem Extra garrafa 1 L - El Corte Inglés",
    "times": 1,
    "avg_qty": 1,
    "last_added": "2026-12-04T12:43:28Z",
    "score": 1
  },
  {
    "product_id": "B052018820203109",
    "description": "Iogurte Grego Natural embalagem 900 g - Danone Oikos",
    "times": 1,
    "avg_qty": 2,
    "last_added": "2026-12-04T12:43:17Z",
    "score": 1
  },
  {
    "product_id": "B052020616600258",
    "description": "Leite Meio Gordo 1 L - Nova Açores",
    "times": 1,
    "avg_qty": 2,
    "last_added": "2026-12-04T12:43:25Z",
    "score": 1
  }
]
```

$ elcorteingles-supermercado-pp-cli usual --to-cart --limit 1 --dry-run --json
exit=0
```
{
  "action": "usual to cart",
  "dry_run": true,
  "results": [
    {
      "line": "Leite Meio Gordo embalagem 1 L - Mimosa",
      "query": "B052020616600043",
      "status": "matched",
      "qty": 1,
      "qty_note": "rounded to sale increment",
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
      "candidates": []
    }
  ],
  "written": 0,
  "skipped": 0
}
```

$ elcorteingles-supermercado-pp-cli usual --to-cart --limit 1 --yes --json
exit=0
```
{
  "action": "usual to cart",
  "dry_run": false,
  "results": [
    {
      "line": "Leite Meio Gordo embalagem 1 L - Mimosa",
      "query": "B052020616600043",
      "status": "matched",
      "qty": 1,
      "qty_note": "rounded to sale increment",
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
      "candidates": []
    }
  ],
  "written": 1,
  "skipped": 0
}
```

$ elcorteingles-supermercado-pp-cli cart show --json --select lines.description
exit=0
```
{
  "meta": {
    "source": "live"
  },
  "results": {
    "checkoutUrl": "/purchase/food/v2/cesta/",
    "identifier": "<id>",
    "last_get_cart_timespan": 1796388391306,
    "order_messages": [],
    "origin": "firefly",
    "price_specification": {
      "total_amount": "0,90 €",
      "subtotal_amount": "0,90 €",
      "original_shipping_amount": "6,90 €",
      "container_price": {
        "amount": "0,00 €"
      },
      "total_amount_minibasket": "0,90",
      "discounts": "0,00 €",
      "subtotal_discount": "0,00 €"
    },
    "product_quantity": 1,
    "products": [
      {
        "data_layer": "<id>",
        "identifier": "<id>-1-1",
        "offer": {
          "badges": [
            {},
            {},
            {},
            {},
            {},
            {}
          ],
          "identifier": "052020616600043   ",
          "item_offered": {
            "media_o
```

$ elcorteingles-supermercado-pp-cli cart clear --yes --json
exit=0
```
{
  "dry_run": false,
  "lines": 1,
  "removed": 1
}
```

$ elcorteingles-supermercado-pp-cli cart show --json --select lines
exit=0
```
{
  "meta": {
    "source": "live"
  },
  "results": {
    "checkoutUrl": "/purchase/food/v2/cesta/",
    "identifier": "<id>",
    "last_get_cart_timespan": 1796388392306,
    "order_messages": [],
    "origin": "firefly",
    "price_specification": {
      "total_amount_minibasket": "",
      "total_amount": "0,00 €",
      "discounts": "0,00 €",
      "subtotal_amount": "0,00 €",
      "subtotal_discount": "0,00 €",
      "original_shipping_amount": "0,00 €",
      "container_price": {
        "amount": "0,00 €"
      }
    },
    "product_quantity": 0,
    "products": [],
    "selfService": false,
    "shippingMethod": {
      "identifier": "<id>-1",
      "delivery_method": {
        "name": "home_delivery"
      },
      "delivery_address": {
        "center": {
          "identifier": "0142",
          "company": {
            "identifier": "052"
          }
        },
        "po
```

Cleanup: cart clear --yes; cart back to 0 lines. Ledger lived only in the disposable HOME (deleted).
