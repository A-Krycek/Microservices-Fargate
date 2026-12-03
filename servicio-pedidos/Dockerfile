FROM golang:1.24-alpine AS compilador
WORKDIR /srv
COPY go.mod main.go ./
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o app-pedidos .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /srv
COPY --from=compilador /srv/app-pedidos .
ENV SQLITE_FILE=/datos/orders.db
EXPOSE 8002
CMD ["./app-pedidos"]
