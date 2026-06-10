# Build from the REPO ROOT: docker build -f web/docs/Dockerfile .
# The docs app reads ../../docs at request time, so the markdown ships in
# the runtime image at the same relative location.
FROM node:22-alpine AS build
RUN corepack enable
WORKDIR /repo
COPY . .
RUN pnpm install --frozen-lockfile
ENV NEXT_TELEMETRY_DISABLED=1 BUILD_STANDALONE=1
RUN pnpm --filter "docs..." build

FROM node:22-alpine
WORKDIR /app
COPY --from=build --chown=node:node /repo/web/docs/.next/standalone ./
COPY --from=build --chown=node:node /repo/web/docs/.next/static ./web/docs/.next/static
COPY --from=build --chown=node:node /repo/docs ./docs
USER node
ENV PORT=3001 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
EXPOSE 3001
CMD ["node", "web/docs/server.js"]
