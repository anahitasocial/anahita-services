FROM alpine:latest
RUN mkdir /app

COPY curation-service/app-binary /app

# Run the server executable
CMD [ "/app/app-binary" ]
