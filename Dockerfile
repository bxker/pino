FROM node:24.24.0-alpine3.25
WORKDIR /app
COPY app/ /app/
ENV APP_DIR=/app DATA_DIR=/data PORT=8080
# Mount a volume on /data that uid 1000 ("node") can write to.
USER 1000:1000
EXPOSE 8080
CMD ["node", "/app/server.js"]
