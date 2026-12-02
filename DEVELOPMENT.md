# Development preview

Clone the repository, copy `.env.example` to `.env`, set a unique password of at least 16 characters, and run `docker compose up -d --build`. Default localhost port 18080. Username admin. Use an SSH tunnel or private HTTPS proxy; do not expose Basic authentication over public HTTP. Only fixture media is mounted read-only. Run `go test ./...` on Linux. Reports are in memory. React, SQLite, sessions, PWA and media server adapters are pending. No deletion functionality.
