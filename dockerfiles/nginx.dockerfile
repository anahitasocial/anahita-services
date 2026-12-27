FROM public.ecr.aws/docker/library/nginx:latest
EXPOSE 80 443

# The web app's origin, allowed to call the API with the session cookie.
# Set it to the app's public address on a live site.
ENV WEB_ORIGIN=http://localhost:3000

COPY nginx/nginx.conf /etc/nginx/nginx.conf
COPY nginx/templates /etc/nginx/templates
COPY nginx/index.html /etc/nginx/html/index.html

# How the gateway is reached, and how it reaches message-service, written
# before nginx starts (anahita-web roadmap row 248).
COPY --chmod=755 nginx/tls.sh /docker-entrypoint.d/40-anahita-tls.sh
