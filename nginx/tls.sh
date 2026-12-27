#!/bin/sh
# How the gateway is reached, and how it reaches message-service, decided at
# start-up (anahita-web roadmap row 248). The nginx image runs this from
# /docker-entrypoint.d before nginx starts; a mistake here stops the
# container, so that nothing is ever sent in the clear by accident.
#
# GRPC_TLS on or off, as the services read it (anahita-libs/grpctls):
# unset, on unless ENV is dev or unset. GATEWAY_TLS on or off: unset, as
# GRPC_TLS.
#
# 1. GATEWAY_TLS on: the gateway answers on port 443 alone, over mutual
#    TLS, to a caller holding a certificate from the installation's
#    authority (the ingress controller); port 80 answers /ping alone, for
#    the probes. Every Kubernetes overlay, the ones for development too.
# 2. GATEWAY_TLS off: it answers on port 80, as docker-compose's gateway
#    does for the web app on localhost, with no ingress controller in
#    front of it.
# 3. GRPC_TLS on: it reaches message-service over mutual TLS, presenting
#    its own certificate; docker-compose too, so that the path is tried on
#    every developer's machine. Off: plain HTTP, for a cluster that
#    encrypts its network itself.
#
# Its certificate is GRPC_TLS_DIR's (/run/secrets/grpc): tls.crt, tls.key
# and ca.crt, from cert-manager (anahita-grpc-gateway). nginx reads them
# when it starts and when it is reloaded: a renewed one is noticed within
# a minute, and nginx reloaded, as the services notice theirs.
set -eu

dir="${GRPC_TLS_DIR:-/run/secrets/grpc}"
out=/etc/nginx/conf.d

case "$(echo "${GRPC_TLS:-}" | tr '[:upper:]' '[:lower:]')" in
    on) tls=on ;;
    off) tls=off ;;
    "") if [ -n "${ENV:-}" ] && [ "$ENV" != dev ]; then tls=on; else tls=off; fi ;;
    *) echo "tls.sh: GRPC_TLS must be on or off, not ${GRPC_TLS}" >&2; exit 1 ;;
esac

case "$(echo "${GATEWAY_TLS:-}" | tr '[:upper:]' '[:lower:]')" in
    on) inbound=on ;;
    off) inbound=off ;;
    "") inbound="$tls" ;;
    *) echo "tls.sh: GATEWAY_TLS must be on or off, not ${GATEWAY_TLS}" >&2; exit 1 ;;
esac

if [ "$tls" = on ] || [ "$inbound" = on ]; then
    for file in tls.crt tls.key ca.crt; do
        if [ ! -r "$dir/$file" ]; then
            echo "tls.sh: TLS is on, and $dir/$file cannot be read (set GRPC_TLS_DIR, or GRPC_TLS and GATEWAY_TLS off)" >&2
            exit 1
        fi
    done
fi

# How the gateway is reached: inside its one server block.
if [ "$inbound" = on ]; then
    cat > "$out/anahita-listen.conf" <<EOF
listen 443 ssl;
ssl_protocols TLSv1.3;
ssl_certificate $dir/tls.crt;
ssl_certificate_key $dir/tls.key;
ssl_client_certificate $dir/ca.crt;
ssl_verify_client on;
EOF
    # Port 80, for the probes alone.
    cat > "$out/anahita-probes.conf" <<'EOF'
server {
    listen 80 default_server;
    location = /ping {
        access_log off;
        default_type text/plain;
        return 200 "pong";
    }
    location / {
        return 404;
    }
}
EOF
else
    echo "listen 80;" > "$out/anahita-listen.conf"
    : > "$out/anahita-probes.conf"
fi

# How message-service is reached: its upstream, in the http block, and
# the proxy_pass of /messages/.
if [ "$tls" = on ]; then
    cat > "$out/anahita-messages-upstream.conf" <<'EOF'
upstream message-service {
    server message-service:443;
}
EOF
    cat > "$out/anahita-to-messages.conf" <<EOF
proxy_pass https://message-service;
proxy_ssl_protocols TLSv1.3;
proxy_ssl_certificate $dir/tls.crt;
proxy_ssl_certificate_key $dir/tls.key;
proxy_ssl_trusted_certificate $dir/ca.crt;
proxy_ssl_verify on;
proxy_ssl_verify_depth 2;
proxy_ssl_name message-service;
proxy_ssl_server_name on;
proxy_ssl_session_reuse on;
EOF
else
    cat > "$out/anahita-messages-upstream.conf" <<'EOF'
upstream message-service {
    server message-service:80;
}
EOF
    echo "proxy_pass http://message-service;" > "$out/anahita-to-messages.conf"
fi

echo "tls.sh: answering over TLS (GATEWAY_TLS): $inbound; message-service over TLS (GRPC_TLS): $tls"

# A renewed certificate: nginx reloaded within a minute.
if [ "$tls" = on ] || [ "$inbound" = on ]; then
    (
        seen="$(cat "$dir/tls.crt" "$dir/ca.crt" | cksum)"
        while sleep 60; do
            now="$(cat "$dir/tls.crt" "$dir/ca.crt" 2>/dev/null | cksum)"
            if [ "$now" != "$seen" ]; then
                seen="$now"
                echo "tls.sh: a renewed certificate; reloading nginx"
                nginx -s reload || echo "tls.sh: the reload failed" >&2
            fi
        done
    ) </dev/null &
fi
