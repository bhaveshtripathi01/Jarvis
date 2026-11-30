# Local deployment

Follow the [README](../README.md) to create `.env` and start the stack. The Docker daemon must be reachable and able to pull images. Builds need npm and Go dependency access.

```sh
docker compose ps -a
docker compose logs migrate api web
docker compose run --rm migrate
docker compose down
```

`down` preserves the named volumes. Keep the original database password when reusing the PostgreSQL volume. Updating `.env` alone does not rotate an initialized PostgreSQL user's password.

The normal build uses the lockfile and Go checksums when present. This workspace could not generate either file. In a network-enabled environment, initialize them before verifying reproducible builds.

```sh
(cd apps/web && npm install --package-lock-only)
(cd backend && go mod tidy)
```

The image builds can bootstrap dependency resolution if those files are missing. In that case the resolved dependencies and generated metadata stay inside the build stage. Use the host commands above to retain the resolved manifests in the workspace.
