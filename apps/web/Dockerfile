# syntax=docker/dockerfile:1.7

# ---------------------------------------------------------------------------
# base — pnpm via corepack
# ---------------------------------------------------------------------------
FROM node:22-alpine AS base

# corepack pins pnpm to the version in package.json's packageManager field, so
# CI, local dev and the image all resolve the same lockfile the same way.
RUN corepack enable

WORKDIR /app

# ---------------------------------------------------------------------------
# deps
# ---------------------------------------------------------------------------
FROM base AS deps

# Only the manifests, so this layer is cached until a dependency actually changes.
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json ./apps/web/
COPY packages/api-client/package.json ./packages/api-client/

# --frozen-lockfile fails if the lockfile and manifests disagree, rather than
# silently resolving something different from what was tested.
RUN --mount=type=cache,target=/pnpm/store \
    pnpm install --frozen-lockfile

# ---------------------------------------------------------------------------
# build
# ---------------------------------------------------------------------------
FROM base AS build

COPY --from=deps /app/node_modules ./node_modules
COPY --from=deps /app/apps/web/node_modules ./apps/web/node_modules
COPY . .

# NEXT_PUBLIC_* values are inlined into the client bundle at BUILD time, not read
# at runtime. They must therefore be build args — passing them only as runtime env
# leaves `undefined` baked into the JavaScript, which surfaces as fetches to
# "undefined/api/v1/..." in the browser.
ARG NEXT_PUBLIC_API_URL
ARG NEXT_PUBLIC_SITE_URL
ARG API_INTERNAL_URL
ENV NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL} \
    NEXT_PUBLIC_SITE_URL=${NEXT_PUBLIC_SITE_URL} \
    API_INTERNAL_URL=${API_INTERNAL_URL} \
    NEXT_TELEMETRY_DISABLED=1

RUN pnpm --dir apps/web build

# ---------------------------------------------------------------------------
# runtime
# ---------------------------------------------------------------------------
FROM node:22-alpine AS runner

WORKDIR /app

ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0

# A dedicated unprivileged user. node:alpine runs as root by default, and a
# Next.js server has no reason to.
RUN addgroup -g 1001 -S nodejs && adduser -S -u 1001 -G nodejs nextjs

# Next's standalone output bundles only the modules actually reached at runtime,
# which is a fraction of node_modules. Copying the whole tree instead would add
# several hundred megabytes of build-only dependencies to the image.
COPY --from=build --chown=nextjs:nodejs /app/apps/web/.next/standalone ./
COPY --from=build --chown=nextjs:nodejs /app/apps/web/.next/static ./apps/web/.next/static
COPY --from=build --chown=nextjs:nodejs /app/apps/web/public ./apps/web/public

# The MDX articles. Every published post is prerendered at build time, so the
# runtime rarely reads these — but a post added to the database after the build
# renders on demand (dynamicParams is on), and that path reads the file. Without
# this the article would 404 from a filesystem miss rather than render.
COPY --from=build --chown=nextjs:nodejs /app/apps/web/content ./apps/web/content

USER nextjs

EXPOSE 3000

# node -e rather than curl, so the image needs no HTTP client installed.
HEALTHCHECK --interval=15s --timeout=5s --start-period=25s --retries=3 \
    CMD node -e "require('http').get('http://127.0.0.1:3000/',r=>process.exit(r.statusCode<400?0:1)).on('error',()=>process.exit(1))"

CMD ["node", "apps/web/server.js"]
