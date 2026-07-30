FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/target .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/target /target
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/target"]
