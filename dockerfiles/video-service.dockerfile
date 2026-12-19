FROM public.ecr.aws/docker/library/alpine:latest

# ffmpeg draws an audio post's listening card when it is first asked for,
# in DejaVu Sans, free to use (roadmap row 184 of anahita-web).
RUN apk add --no-cache ffmpeg font-dejavu \
    && mkdir /app

COPY video-service/app-binary /app

# Run the server executable
CMD [ "/app/app-binary" ]
