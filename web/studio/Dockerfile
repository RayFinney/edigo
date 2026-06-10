# Build from the REPO ROOT: docker build -f web/studio/Dockerfile .
FROM node:22-alpine AS build
RUN corepack enable
WORKDIR /repo
COPY . .
RUN pnpm install --frozen-lockfile
ENV NEXT_TELEMETRY_DISABLED=1 BUILD_STANDALONE=1
RUN pnpm --filter "studio..." build

FROM node:22-alpine
WORKDIR /app
COPY --from=build --chown=node:node /repo/web/studio/.next/standalone ./
COPY --from=build --chown=node:node /repo/web/studio/.next/static ./web/studio/.next/static
USER node
ENV PORT=3002 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
EXPOSE 3002
CMD ["node", "web/studio/server.js"]
