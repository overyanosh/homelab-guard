#!/usr/bin/env bash
# Configure Authentik for Homelab Guard (groups, scope mapping, OIDC provider,
# application) and print the environment variables to deploy with.
#
#   AUTHENTIK_URL=https://sso.example.com \
#   AUTHENTIK_TOKEN=<api token> \
#   GUARD_URL=https://guard.example.com \
#   AUTHENTIK_ADMIN_USER=akadmin \
#   ./deploy/setup-authentik.sh
#
# Requires: curl, jq. The token needs permission to manage groups, providers and
# applications (Authentik admin token).
set -euo pipefail

AUTHENTIK_URL="${AUTHENTIK_URL:?set AUTHENTIK_URL (e.g. https://sso.example.com)}"
AUTHENTIK_TOKEN="${AUTHENTIK_TOKEN:?set AUTHENTIK_TOKEN (Authentik API token)}"
GUARD_URL="${GUARD_URL:-http://localhost:9015}"
ADMIN_GROUP="${ADMIN_GROUP:-homelab_guard_admin}"
USER_GROUP="${USER_GROUP:-homelab_guard_user}"
APP_NAME="${APP_NAME:-Homelab Guard}"
APP_SLUG="${APP_SLUG:-homelab-guard}"
PROVIDER_NAME="${PROVIDER_NAME:-homelab-guard}"
AUTHENTIK_ADMIN_USER="${AUTHENTIK_ADMIN_USER:-}"
EXTRA_REDIRECTS="${EXTRA_REDIRECTS:-}"

API="${AUTHENTIK_URL%/}/api/v3"
AUTH=(-H "Authorization: Bearer ${AUTHENTIK_TOKEN}" -H "Content-Type: application/json")

api() { # api METHOD PATH [BODY]
  local method="$1" path="$2" body="${3:-}" out rc
  if [ -n "$body" ]; then
    out=$(curl -sS -X "$method" "${AUTH[@]}" -d "$body" -w '\n%{http_code}' "${API}${path}") || true
  else
    out=$(curl -sS -X "$method" "${AUTH[@]}" -w '\n%{http_code}' "${API}${path}") || true
  fi
  rc="${out##*$'\n'}"
  out="${out%$'\n'*}"
  if [ "$rc" != "200" ] && [ "$rc" != "201" ] && [ "$rc" != "204" ]; then
    echo "ERREUR ${method} ${path} -> HTTP ${rc}: ${out}" >&2
    return 1
  fi
  printf '%s' "$out"
}

echo "==> Authentik: ${API}"

# --- 1. groups --------------------------------------------------------------
ensure_group() {
  local name="$1"
  local pk
  pk=$(api GET "/core/groups/?name=${name}" | jq -r '.results[0].pk // empty')
  if [ -n "$pk" ]; then
    echo "  groupe ${name} déjà présent (pk=${pk})"
    echo "$pk"
    return
  fi
  pk=$(api POST "/core/groups/" "$(jq -nc --arg n "$name" '{name:$n, is_superuser:false}')" | jq -r '.pk')
  echo "  groupe ${name} créé (pk=${pk})"
  echo "$pk"
}

ADMIN_PK="$(ensure_group "$ADMIN_GROUP" | tail -1)"
USER_PK="$(ensure_group "$USER_GROUP" | tail -1)"

# --- 2. scope mapping exposing "groups" ------------------------------------
MAPPING_NAME="Homelab Guard groups"
MAPPING_PK=$(api GET "/propertymappings/provider/scope/?scope_name=groups" \
  | jq -r --arg n "$MAPPING_NAME" '.results[] | select(.name==$n) | .pk' | head -1)
if [ -z "$MAPPING_PK" ]; then
  EXPR='return {"groups": [group.name for group in user.ak_groups.all()]}'
  MAPPING_PK=$(api POST "/propertymappings/provider/scope/" "$(jq -nc \
    --arg n "$MAPPING_NAME" --arg e "$EXPR" \
    '{name:$n, scope_name:"groups", description:"Expose les groupes Authentik", expression:$e}')" | jq -r '.pk')
  echo "  scope mapping 'groups' créé (pk=${MAPPING_PK})"
else
  echo "  scope mapping 'groups' déjà présent (pk=${MAPPING_PK})"
fi

# --- 3. default flows + scope mappings -------------------------------------
AUTH_FLOW=$(api GET "/flows/instances/?slug=default-provider-authorization-explicit-consent" | jq -r '.results[0].pk // empty')
[ -n "$AUTH_FLOW" ] || AUTH_FLOW=$(api GET "/flows/instances/?designation=authorization&page_size=1" | jq -r '.results[0].pk // empty')
INVALIDATION_FLOW=$(api GET "/flows/instances/?slug=default-invalidation-flow" | jq -r '.results[0].pk // empty')
[ -n "$INVALIDATION_FLOW" ] || INVALIDATION_FLOW=$(api GET "/flows/instances/?designation=invalidation&page_size=1" | jq -r '.results[0].pk // empty')
[ -n "$AUTH_FLOW" ] || { echo "flow d'autorisation introuvable"; exit 1; }
[ -n "$INVALIDATION_FLOW" ] || { echo "flow d'invalidation introuvable"; exit 1; }

DEFAULT_MAPPINGS=$(api GET "/propertymappings/provider/scope/?page_size=200" \
  | jq -c '[.results[] | select(.name | test("OpenID|OAuth Mapping")) | .pk]')
MAPPINGS=$(echo "$DEFAULT_MAPPINGS" | jq -c --arg pk "$MAPPING_PK" '. + [$pk] | unique')

# Since Authentik 2024.10 each redirect URI is an object {matching_mode,url}.
REDIRECTS=$(jq -nc --arg u "${GUARD_URL%/}/auth/callback" --arg extra "$EXTRA_REDIRECTS" \
  '([ $u ] + ($extra | split(",") | map(select(length>0)))) | map({matching_mode:"strict", url:.})')

# --- 4. provider ------------------------------------------------------------
PROVIDER_PK=$(api GET "/providers/oauth2/?name=${PROVIDER_NAME}" | jq -r '.results[0].pk // empty')
if [ -z "$PROVIDER_PK" ]; then
  BODY=$(jq -nc --arg n "$PROVIDER_NAME" --arg af "$AUTH_FLOW" --arg inf "$INVALIDATION_FLOW" \
    --argjson r "$REDIRECTS" --argjson m "$MAPPINGS" \
    '{name:$n, authorization_flow:$af, invalidation_flow:$inf, client_type:"confidential",
      grant_types:["authorization_code","refresh_token"],
      access_code_validity:"minutes=5", redirect_uris:$r, property_mappings:$m,
      sub_mode:"hashed_user_id", include_claims_in_id_token:true}')
  PROVIDER_PK=$(api POST "/providers/oauth2/" "$BODY" | jq -r '.pk')
  echo "  provider OIDC créé (pk=${PROVIDER_PK})"
else
  BODY=$(jq -nc --argjson r "$REDIRECTS" --argjson m "$MAPPINGS" \
    '{redirect_uris:$r, property_mappings:$m, include_claims_in_id_token:true,
      grant_types:["authorization_code","refresh_token"]}')
  api PATCH "/providers/oauth2/${PROVIDER_PK}/" "$BODY" >/dev/null
  echo "  provider OIDC mis à jour (pk=${PROVIDER_PK})"
fi

# --- 5. application ---------------------------------------------------------
APP_PK=$(api GET "/core/applications/?slug=${APP_SLUG}" | jq -r '.results[0].pk // empty')
if [ -z "$APP_PK" ]; then
  APP_PK=$(api POST "/core/applications/" "$(jq -nc --arg n "$APP_NAME" --arg s "$APP_SLUG" --arg p "$PROVIDER_PK" \
    '{name:$n, slug:$s, provider:$p, meta_launch_url:"", policy_engine_mode:"any"}')" | jq -r '.pk')
  echo "  application '${APP_NAME}' créée (pk=${APP_PK})"
else
  api PATCH "/core/applications/${APP_PK}/" "$(jq -nc --arg p "$PROVIDER_PK" '{provider:$p}')" >/dev/null
  echo "  application '${APP_NAME}' mise à jour (pk=${APP_PK})"
fi

# --- 6. optional: add a user to the admin group ----------------------------
if [ -n "$AUTHENTIK_ADMIN_USER" ]; then
  USER_PK=$(api GET "/core/users/?username=${AUTHENTIK_ADMIN_USER}" | jq -r '.results[0].pk // empty')
  if [ -n "$USER_PK" ]; then
    api POST "/core/groups/${ADMIN_PK}/add_user/" "$(jq -nc --arg u "$USER_PK" '{pk:$u}')" >/dev/null
    echo "  ${AUTHENTIK_ADMIN_USER} ajouté au groupe ${ADMIN_GROUP}"
  else
    echo "  ⚠ utilisateur ${AUTHENTIK_ADMIN_USER} introuvable"
  fi
fi

# --- 7. credentials ---------------------------------------------------------
PROVIDER_JSON=$(api GET "/providers/oauth2/${PROVIDER_PK}/")
CLIENT_ID=$(echo "$PROVIDER_JSON" | jq -r '.client_id')
CLIENT_SECRET=$(echo "$PROVIDER_JSON" | jq -r '.client_secret')
ISSUER="${AUTHENTIK_URL%/}/application/o/${APP_SLUG}/"

cat <<EOF

============================================================
Variables à ajouter à deploy/.env (puis redémarrer le conteneur) :

OIDC_ISSUER=${ISSUER}
OIDC_CLIENT_ID=${CLIENT_ID}
OIDC_CLIENT_SECRET=${CLIENT_SECRET}
OIDC_REDIRECT_URL=${GUARD_URL%/}/auth/callback
OIDC_SCOPES=openid profile email groups
OIDC_ADMIN_GROUP=${ADMIN_GROUP}
OIDC_USER_GROUP=${USER_GROUP}

Groupes Authentik : ${ADMIN_GROUP} (admin, lecture compose/.env) et ${USER_GROUP} (utilisateur).
Sans appartenance à l'un de ces groupes, la connexion est refusée (403).
============================================================
EOF
