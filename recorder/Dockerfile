FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/wrir .

FROM alpine:3.20
RUN apk add --no-cache ffmpeg tzdata ca-certificates
ENV TZ=America/New_York

# Copy the compiled binary from the builder stage
COPY --from=builder /bin/wrir /bin/wrir

WORKDIR /app
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/bin/wrir"]
CMD ["run", "--bind", ":8080"]