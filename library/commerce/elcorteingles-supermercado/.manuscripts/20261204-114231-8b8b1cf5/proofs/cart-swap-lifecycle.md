# cart swap lifecycle (live)

Sandbox: disposable HOME (empty local ledger) with the operator-approved session injected via config override; writes go to the account default shopping list / cart, which started empty and is returned to empty. Checkout never touched.

$ elcorteingles-supermercado-pp-cli cart add leite meio gordo --qty 2 --json
exit=0
```
{
  "action": "cart add",
  "dry_run": false,
  "results": [
    {
      "line": "2 leite meio gordo",
      "query": "leite meio gordo",
      "status": "matched",
      "qty": 2,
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

$ elcorteingles-supermercado-pp-cli cart swap leite --cheaper --json
exit=0
```
{
  "from": {
    "line_id": "<id>-1-1",
    "product_id": "B052020616600043",
    "description": "Leite Meio Gordo embalagem 1 L",
    "brand": "Mimosa",
    "qty": 2,
    "line_price": 1.8,
    "line_sale_price": 1.8,
    "unit_price": 0.9,
    "unit": "Litro",
    "total": 1.8,
    "sales_reference": "052020616600043",
    "category": "Leite UHT",
    "sale_type": "SALE_TYPE_UNIT"
  },
  "to": {
    "id": "B052020616600258",
    "description": "Leite Meio Gordo 1 L - Nova Açores",
    "brand": "nova açores",
    "price": 0.88,
    "sale_price": 0.88,
    "unit_price": 0.88,
    "unit": "Litro",
    "on_promo": false,
    "sale_type": "SALE_TYPE_UNIT",
    "min_qty": 1,
    "max_qty": 999,
    "step_qty": 1,
    "sales_reference": "052020616600258",
    "url": "/supermercado/B052020616600258-nova-acores-leite-meio-gordo-1-l/"
  },
  "qty": 2,
  "reason": "cheaper per litro: 0,88 € vs 0
```

$ elcorteingles-supermercado-pp-cli cart show --json --select lines.description,lines.qty
exit=0
```
{
  "meta": {
    "source": "live"
  },
  "results": {
    "checkoutUrl": "/purchase/food/v2/cesta/",
    "identifier": "<id>",
    "last_get_cart_timespan": 1796388385689,
    "order_messages": [],
    "origin": "firefly",
    "price_specification": {
      "total_amount": "1,76 €",
      "subtotal_amount": "1,76 €",
      "original_shipping_amount": "6,90 €",
      "container_price": {
        "amount": "0,00 €"
      },
      "total_amount_minibasket": "1,76",
      "discounts": "0,00 €",
      "subtotal_discount": "0,00 €"
    },
    "product_quantity": 2,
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
            {},
            {}
          ],
          "identifier": "052020616600258   ",
          "item_offered": {
    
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
    "last_get_cart_timespan": 1796388386724,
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

Cleanup: cart clear --yes; cart back to 0 lines.
