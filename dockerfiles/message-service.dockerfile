FROM public.ecr.aws/docker/library/alpine:latest
# heif-convert reads a HEIC or an AVIF picture, for a chat's photo, as
# identity-image-service does for a profile photo (roadmap row 135).
RUN apk add --no-cache libheif-tools && mkdir /app

COPY message-service/app-binary /app

# Run the server executable
CMD [ "/app/app-binary" ]
