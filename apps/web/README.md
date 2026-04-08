# Web (`apps/web`)

React + TypeScript (Vite). **Only** talks to backends over the network.

## Setup

```bash
cp .env.example .env
npm install   # from repo root, or here with workspace
npm run dev   # from repo root: npm run dev -w web
```

## Boundaries

ESLint blocks imports that reference `services/*`. Generated OpenAPI clients should live under
`src/generated/` (add when codegen is wired).
