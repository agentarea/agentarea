# syntax=docker.io/docker/dockerfile:1

FROM node:24.22.3-alpine3.24 AS base

# Install dependencies only when needed
FROM base AS deps
RUN apk add --no-cache libc6-compat
WORKDIR /app

# Copy package files
COPY package.json pnpm-lock.yaml* pnpm-workspace.yaml* .npmrc* .pnpmfile.cjs ./
COPY packages/ ./packages/

RUN --mount=type=cache,id=pnpm-store,target=/root/.local/share/pnpm/store \
  corepack prepare pnpm@9.15.4 --activate && \
  corepack enable pnpm && \
  pnpm i --frozen-lockfile


# Rebuild the source code only when needed
FROM base AS builder
WORKDIR /app
ARG APP_VERSION=0.0.0
ENV NEXT_PUBLIC_APP_VERSION=$APP_VERSION
ARG PLATFORM_IMAGE_TAG=
ENV NEXT_PUBLIC_PLATFORM_IMAGE_TAG=$PLATFORM_IMAGE_TAG
COPY --from=deps /app/node_modules ./node_modules
# Copy packages without their node_modules (we use TypeScript source directly)
COPY --from=deps /app/packages ./packages
COPY . .

RUN --mount=type=cache,id=nextjs-cache,target=/app/.next/cache \
  corepack prepare pnpm@9.15.4 --activate && \
  corepack enable pnpm && \
  pnpm run build

# Production image, copy all the files and run next
FROM base AS runner
WORKDIR /app
ARG APP_VERSION=0.0.0

ENV NODE_ENV=production
ENV NEXT_PUBLIC_APP_VERSION=$APP_VERSION

# The standalone server needs node alone; npm and corepack only add CVEs.
RUN apk upgrade --no-cache && \
    rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack \
      /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack && \
    addgroup --system --gid 1001 nodejs && \
    adduser --system --uid 1001 nextjs

COPY --from=builder /app/public ./public

# Set the correct permission for prerender cache
RUN mkdir .next && chown nextjs:nodejs .next

# Automatically leverage output traces to reduce image size
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static

USER nextjs

EXPOSE 3000

ENV PORT=3000
ENV HOSTNAME="0.0.0.0"
CMD ["node", "server.js"]
