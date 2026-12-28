FROM public.ecr.aws/docker/library/alpine:latest
# heif-convert reads a HEIC or an AVIF picture, for a chat's photo, as
# identity-image-service does for a profile photo (roadmap row 135).
# ffmpeg makes a voice note (anahita-web row 256): it reads files strangers
# recorded, so it runs as voice, nobody in particular, never as the service
# that holds the keys (message-service/voice).
RUN apk add --no-cache libheif-tools ffmpeg \
    && mkdir /app \
    && adduser -D -H -u 10001 voice

COPY message-service/app-binary /app

# Run the server executable
CMD [ "/app/app-binary" ]
