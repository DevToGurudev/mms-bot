test:
	go test ./...

run:
	set -a && . ./.env && set +a && go run .

fmt:
	gofmt -l -w .
