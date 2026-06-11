# Build from the REPO ROOT: docker build -f web/demo/Dockerfile .
# NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS is baked at BUILD time (CSP + bridge
# allowlist): pass it as a build arg for visual-editor support.
FROM node:22-alpine AS build
RUN corepack enable
WORKDIR /repo
COPY . .
RUN pnpm install --frozen-lockfile
ARG NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=""
ENV NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=$NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS
# rewrites (asset proxy) are evaluated at build time — pass the in-network URL
ARG EDIGO_BASE_URL=http://localhost:8080
ENV EDIGO_BASE_URL=$EDIGO_BASE_URL
ENV NEXT_TELEMETRY_DISABLED=1 BUILD_STANDALONE=1
RUN pnpm --filter "demo..." build

FROM node:22-alpine
WORKDIR /app
COPY --from=build --chown=node:node /repo/web/demo/.next/standalone ./
COPY --from=build --chown=node:node /repo/web/demo/.next/static ./web/demo/.next/static
USER node
ENV PORT=3000 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
EXPOSE 3000
CMD ["node", "web/demo/server.js"]
