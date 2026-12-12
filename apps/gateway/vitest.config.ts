import { defineConfig } from "vitest/config";

export default defineConfig({
    // Test against the TypeScript source of @iotflow/shared, so no build is needed first.
    resolve: { conditions: ["@iotflow/source"] },
});
