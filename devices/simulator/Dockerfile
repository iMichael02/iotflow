# Build context: the repository root (the device simulator depends on packages/shared).
FROM node:24-slim AS build
RUN npm install --global pnpm@11.23.0
WORKDIR /repo
COPY pnpm-lock.yaml pnpm-workspace.yaml package.json ./
COPY packages/shared/package.json packages/shared/
COPY devices/simulator/package.json devices/simulator/
RUN pnpm install --frozen-lockfile --filter @iotflow/device-simulator...
COPY packages/shared packages/shared
COPY devices/simulator devices/simulator
RUN pnpm --filter @iotflow/device-simulator... build \
    && pnpm --filter @iotflow/device-simulator deploy --legacy --prod /out \
    && cd /out && rm -rf src test Dockerfile tsconfig.json vitest.config.ts

FROM node:24-slim
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=node:node /out ./
USER node
CMD ["node", "dist/index.js"]
