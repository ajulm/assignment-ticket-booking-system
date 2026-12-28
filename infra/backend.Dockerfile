# One image with three programs: api, worker and migrate.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.22
RUN adduser -D app
USER app
COPY --from=build /out/ /usr/local/bin/
CMD ["api"]
