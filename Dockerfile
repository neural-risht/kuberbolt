FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/kuberbolt ./cmd/kuberbolt

FROM alpine:3.20
RUN adduser -D -u 1000 kuberbolt
USER kuberbolt
WORKDIR /home/kuberbolt
COPY --from=build /out/kuberbolt /usr/local/bin/kuberbolt
ENTRYPOINT ["kuberbolt"]
