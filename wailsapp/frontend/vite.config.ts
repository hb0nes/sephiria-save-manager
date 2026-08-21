import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [
    svelte(),
    {
      // dist/gitkeep is committed so `go build ./wailsapp` works on a
      // fresh clone (the go:embed needs the directory). Vite empties
      // dist on build; put the marker back.
      name: 'restore-gitkeep',
      closeBundle() {
        writeFileSync(resolve(__dirname, 'dist/gitkeep'), '');
      },
    },
  ],
});
