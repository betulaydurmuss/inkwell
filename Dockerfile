FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/inkwell ./cmd/inkwell

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/inkwell /usr/local/bin/inkwell
USER nonroot:nonroot
WORKDIR /wiki
EXPOSE 8751
ENTRYPOINT ["/usr/local/bin/inkwell"]
CMD ["serve", "-demo", "-addr", "0.0.0.0:8751", "-listen-any", "-read-only"]
