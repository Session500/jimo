import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import { latestRelease, releaseFrom } from './src/product.ts'

async function loadRelease() {
  const token = process.env.GH_TOKEN
  const response = await fetch(latestRelease, {
    headers: token ? { Authorization: 'Bearer ' + token } : {},
    signal: AbortSignal.timeout(15000),
  })
  if (!response.ok) throw new Error('Release lookup failed: ' + response.status)
  const release = releaseFrom(await response.json())
  if (!release) throw new Error('Latest release is missing required packages or SHA256SUMS')
  return release
}

export default defineConfig(async ({ mode }) => ({
  define: {
    __JIMO_RELEASE__: JSON.stringify(mode === 'pages' ? await loadRelease() : null),
  },
  plugins: [
    tanstackStart({
      prerender: {
        enabled: true,
        autoStaticPathsDiscovery: true,
        crawlLinks: false,
        autoSubfolderIndex: true,
      },
    }),
    react(),
  ],
}))
