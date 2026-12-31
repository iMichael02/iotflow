# Build context: the repository root (the gateway depends on packages/shared).
FROM node:24-slim AS build
RUN npm install --global pnpm@11.23.0
WORKDIR /repo
COPY pnpm-lock.yaml pnpm-workspace.yaml package.json ./
COPY packages/shared/package.json packages/shared/
COPY apps/gateway/package.json apps/gateway/
COPY apps/gateway/prisma apps/gateway/prisma
COPY apps/gateway/prisma.config.ts apps/gateway/
RUN pnpm install --frozen-lockfile --filter @iotflow/gateway...
COPY packages/shared packages/shared
COPY apps/gateway apps/gateway
RUN pnpm --filter @iotflow/gateway... build \
    && pnpm --filter @iotflow/gateway deploy --legacy --prod /out
# pnpm deploy does not run the gateway's postinstall, so generate the Prisma client here.
WORKDIR /out
RUN ./node_modules/.bin/prisma generate \
    && rm -rf src test Dockerfile tsconfig.json vitest.config.ts

FROM node:24-slim
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=node:node /out ./
USER node
# Apply pending database migrations, then start. Both are safe to repeat on every start.
CMD ["sh", "-c", "./node_modules/.bin/prisma migrate deploy && exec node dist/src/index.js"]
