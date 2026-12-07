import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// With --mode demo it uses invented data and needs no Go at all.
export default defineConfig(({ mode }) => ({
  plugins: [vue()],
  base: './',
  build: { target: 'safari17', modulePreload: false, outDir: mode === 'demo' ? 'dist-demo' : 'dist' },
}))
