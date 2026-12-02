import {defineConfig} from '@playwright/test';

export default defineConfig({
 testDir: 'tests',
 timeout: 30000,
 workers: 1,
 reporter: 'list',
 use: {viewport: {width: 1440, height: 1000}},
 projects: [
  {
   name: 'chromium',
   use: {
    browserName: 'chromium',
    channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL || undefined,
   },
  },
  {name: 'firefox', use: {browserName: 'firefox'}},
  {name: 'webkit', use: {browserName: 'webkit'}},
 ],
});
