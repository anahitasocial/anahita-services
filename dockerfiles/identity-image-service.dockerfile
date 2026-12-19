FROM public.ecr.aws/docker/library/alpine:latest
# heif-convert reads a HEIC or an AVIF picture (roadmap row 135).
RUN apk add --no-cache libheif-tools && mkdir /app

COPY identity-image-service/app-binary /app

# Run the server executable
CMD [ "/app/app-binary" ]
