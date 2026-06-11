# Build from the REPO ROOT: docker build -f web/studio/Dockerfile .
# EDIGO_BASE_URL is baked at BUILD time (next.config rewrites are evaluated
# during `next build`): pass the in-network CMS URL as a build arg.
FROM node:22-alpine AS build
RUN corepack enable
WORKDIR /repo
COPY . .
RUN pnpm install --frozen-lockfile
ARG EDIGO_BASE_URL=http://localhost:8080
ENV EDIGO_BASE_URL=$EDIGO_BASE_URL
ENV NEXT_TELEMETRY_DISABLED=1 BUILD_STANDALONE=1
RUN pnpm --filter "studio..." build

FROM node:22-alpine
WORKDIR /app
COPY --from=build --chown=node:node /repo/web/studio/.next/standalone ./
COPY --from=build --chown=node:node /repo/web/studio/.next/static ./web/studio/.next/static
COPY --from=build --chown=node:node /repo/web/studio/public ./web/studio/public
USER node
ENV PORT=3002 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
EXPOSE 3002
CMD ["node", "web/studio/server.js"]
