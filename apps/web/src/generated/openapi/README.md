# Generated OpenAPI types

This folder is **generated only**. Do not edit `schema.d.ts` by hand.

```bash
# From repository root
npm run generate:contracts
```

Source of truth: `shared/contracts/openapi/v1/openapi.yaml` (exported from FastAPI). Import types in app
code as:

```ts
import type { paths, components } from '@/generated/openapi/schema';
```
