# translation-service, with Node for the Bergamot helper: Mozilla's
# translation engine is WebAssembly (translation-service/bergamot). The
# engine and the models are fetched when first needed, into /var/lib/translation.
FROM public.ecr.aws/docker/library/node:22-alpine
RUN mkdir -p /app/bergamot /var/lib/translation

COPY translation-service/app-binary /app
COPY translation-service/bergamot/helper.js translation-service/bergamot/bergamot-translator.js translation-service/bergamot/LICENSE.bergamot /app/bergamot/

# Run the server executable
CMD [ "/app/app-binary" ]
