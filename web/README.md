# NyaSub Web

The NyaSub dashboard is derived from FrontTemplate and keeps its sidebar, theme and bilingual shell. It is a static Next.js application; all private data and authorization decisions come from the Go API.

```powershell
npm install
$env:NYA_API_BACKEND = "http://127.0.0.1:8080"
npm run dev
```

Production assets are exported to `out/` by `npm run build` and served by the NyaSub Go process through `NYASUB_WEB_ROOT`.
