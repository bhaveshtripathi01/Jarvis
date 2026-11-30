# Local security

- Start with an owner-readable root `.env` and a generated PostgreSQL password. Compose passes the database values only to PostgreSQL, the API, and the migration runner. Docker administrators can inspect container environment variables. Use `docker compose config --quiet` to validate without rendering credentials.
- Only the web port is published, on `127.0.0.1`. PostgreSQL uses plaintext transport on the project network, and Redis uses network isolation in this phase. Use Docker Engine 28 or newer for localhost-only publishing. Docker documents same-network access to localhost-published ports on older versions. [Docker port publishing](https://docs.docker.com/engine/network/port-publishing/)
- Go services log structured JSON. HTTP logs record method, route template, status, and duration. Health replies and recovery logs omit request payloads, credentials, and raw database or Redis errors.
- The Go API, migration runner, and production Next.js container run as unprivileged users.
- This configuration is for a trusted, single-user machine. The dashboard has no authentication in Phase 1.

The Phase 2 Gemini probe uses synthetic fixtures and an explicit free-project confirmation. The backend reads its Gemini key from the local environment. No AI key is passed through Compose or the browser. See [Gemini data handling](AI.md#data-handling) before enabling it.
