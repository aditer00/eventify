#!/bin/sh
set -eu

# Auto-detect DNS resolver from /etc/resolv.conf so the exact same image works
# on both Docker Compose (127.0.0.11) and Kubernetes (CoreDNS) (Factor V & X).
if [ -z "${NGINX_RESOLVER:-}" ]; then
  NGINX_RESOLVER=$(awk '/^nameserver/ {print $2; exit}' /etc/resolv.conf)
fi
: "${NGINX_RESOLVER:=127.0.0.11}"
: "${API_UPSTREAM:=registrationservice:8080}"

export NGINX_RESOLVER API_UPSTREAM
envsubst '${NGINX_RESOLVER} ${API_UPSTREAM}' < /etc/nginx/nginx.conf.template > /tmp/nginx.conf

if [ "$#" -gt 0 ]; then
  exec "$@"
fi

exec nginx -c /tmp/nginx.conf -g 'daemon off;'
