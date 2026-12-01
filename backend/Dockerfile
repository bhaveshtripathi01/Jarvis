FROM golang:1.26.11-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY backend/ ./
RUN if [ ! -s go.sum ]; then go mod tidy; fi
RUN go build -mod=readonly -trimpath -o /out/api ./cmd/api && \
    go build -mod=readonly -trimpath -o /out/migrate ./cmd/migrate

FROM alpine:3.23.4 AS runtime
USER 65532:65532

FROM runtime AS migrate
COPY --from=build /out/migrate /usr/local/bin/careerpilot-migrate
COPY backend/migrations/ /migrations/
WORKDIR /
ENTRYPOINT ["careerpilot-migrate"]

FROM alpine:3.23.4 AS api
RUN apk add --no-cache poppler-utils=25.12.0-r0 tesseract-ocr=5.5.1-r0 tesseract-ocr-data-eng=5.5.1-r0 tesseract-ocr-data-osd=5.5.1-r0 font-liberation=2.1.5-r2 && \
    install -d -m 0700 -o 65532 -g 65532 /private/resumes /private/screenshots
USER 65532:65532
COPY --from=build /out/api /usr/local/bin/careerpilot-api
ENTRYPOINT ["careerpilot-api"]
