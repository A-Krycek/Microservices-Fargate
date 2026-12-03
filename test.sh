#!/usr/bin/env bash
set -euo pipefail
U=${USERS_URL:-http://localhost:8000}; A=${AUTH_URL:-http://localhost:8001}; O=${ORDERS_URL:-http://localhost:8002}; P=${PRODUCTS_URL:-http://localhost:8003}
for url in "$U" "$A" "$O" "$P"; do curl -fsS "$url/status"; echo; done
post(){ curl -fsS -H 'Content-Type: application/json' -d "$2" "$1"; }
check(){ local url=$1 data=$2 update=$3 item id; item=$(post "$url" "$data"); echo "$item"; id=$(echo "$item" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])'); curl -fsS "$url/$id"; echo; curl -fsS -X PUT -H 'Content-Type: application/json' -d "$update" "$url/$id"; echo; curl -fsS "$url"; echo; curl -fsS -X DELETE "$url/$id"; echo; }
check "$U/users" '{"nombre":"Prueba","correo":"demo@example.com","credencial":"demo"}' '{"nombre":"Editado","correo":"demo@example.com","credencial":"demo"}'
check "$O/orders" '{"cliente":"Demo","producto":"Teclado","cantidad":1}' '{"estado":"despachado"}'
check "$P/products" '{"nombre":"Teclado","precio":20}' '{"precio":25}'
post "$A/login" '{"correo":"usuario@correo.com","clave":"clave123"}'; echo; curl -fsS "$A/historial"; echo
