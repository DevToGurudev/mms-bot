test:
	go test ./...

run:
	set -a && . ./.env && set +a && go run .

fmt:
	gofmt -l -w .

vet:
	go vet ./...

build:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/mms-bot .

# Deliver the binary and the unit; the restart goes through the single sudoers
# rule installed once on the server (see README "Деплой").
deploy: build
	rsync -avz -e ssh dist/mms-bot deploy@46.29.161.180:/opt/mms-bot/mms-bot
	scp -q deploy/mms-bot.service deploy@46.29.161.180:/tmp/mms-bot.service
	ssh deploy@46.29.161.180 'sudo -n systemctl restart mms-bot'
