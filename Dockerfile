FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /hw2-user-manager .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /hw2-user-manager /hw2-user-manager
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/hw2-user-manager"]
