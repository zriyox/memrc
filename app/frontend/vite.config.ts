import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// `vite --mode demo` uses invented data and needs no Go at all.
export default defineConfig({
  plugins: [vue()],
  base: './',
  build: { target: 'safari17', modulePreload: false },
})
