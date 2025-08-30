FROM golang:1.23-alpine AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
RUN go mod tidy && go mod download && go mod verify

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /app/app .

FROM alpine:3.20
WORKDIR /app
COPY --from=build /app/app /app/app
EXPOSE 8081        
ENV PORT=8081
CMD ["/app/app"]
