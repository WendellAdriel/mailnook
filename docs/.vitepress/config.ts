import { copyFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { defineConfig } from 'vitepress'

const siteUrl = 'https://mailnook.wendelladriel.com'
const description = 'A local mail inbox for development and tests, built with Laravel Go.'

export default defineConfig({
  title: 'Mailnook',
  description,
  cleanUrls: true,
  appearance: 'dark',
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
    ['link', { rel: 'icon', type: 'image/png', href: '/favicon-32.png', sizes: '32x32' }],
    ['link', { rel: 'icon', type: 'image/png', href: '/favicon-16.png', sizes: '16x16' }],
    ['link', { rel: 'apple-touch-icon', href: '/logo-512.png' }],
    ['link', { rel: 'preconnect', href: 'https://fonts.googleapis.com' }],
    ['link', { rel: 'preconnect', href: 'https://fonts.gstatic.com', crossorigin: '' }],
    ['link', { rel: 'stylesheet', href: 'https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500;700&display=swap' }],
    ['meta', { name: 'theme-color', content: '#15171C' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:title', content: 'Mailnook' }],
    ['meta', { property: 'og:description', content: description }],
    ['meta', { property: 'og:url', content: siteUrl }],
    ['meta', { property: 'og:image', content: `${siteUrl}/og.png` }],
    ['meta', { property: 'og:image:width', content: '1200' }],
    ['meta', { property: 'og:image:height', content: '630' }],
    ['meta', { property: 'og:image:alt', content: 'Mailnook' }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
    ['meta', { name: 'twitter:image', content: `${siteUrl}/og.png` }],
  ],
  // /install and /install.ps1 serve the installers, for
  // `curl -fsSL https://mailnook.wendelladriel.com/install | sh`.
  buildEnd(config) {
    copyFileSync(resolve(config.root, '../scripts/install.sh'), join(config.outDir, 'install'))
    copyFileSync(resolve(config.root, '../scripts/install.ps1'), join(config.outDir, 'install.ps1'))
  },
  markdown: {
    theme: { light: 'github-dark', dark: 'github-dark' },
  },
  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'mailnook',
    nav: [
      { text: 'Guide', link: '/getting-started/installation' },
      { text: 'JSON API', link: '/reference/api' },
      { text: 'Performance', link: '/reference/performance' },
      { text: 'Changelog', link: '/getting-started/changelog' },
    ],
    sidebar: [
      {
        text: 'Getting Started',
        items: [
          { text: 'Installation', link: '/getting-started/installation' },
          { text: 'Quick start', link: '/getting-started/quick-start' },
          { text: 'Changelog', link: '/getting-started/changelog' },
        ],
      },
      {
        text: 'Guide',
        items: [
          { text: 'Command line', link: '/guide/cli' },
          { text: 'mailnook.yaml', link: '/guide/configuration' },
          { text: 'Inboxes', link: '/guide/inboxes' },
          { text: 'Web inbox', link: '/guide/web-inbox' },
          { text: 'Terminal UI', link: '/guide/terminal-ui' },
          { text: 'Updating', link: '/guide/updating' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'JSON API', link: '/reference/api' },
          { text: 'Security', link: '/reference/security' },
          { text: 'Performance', link: '/reference/performance' },
        ],
      },
    ],
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: 'https://github.com/WendellAdriel/mailnook' }],
    editLink: {
      pattern: 'https://github.com/WendellAdriel/mailnook/edit/main/docs/:path',
      text: 'Edit this page on GitHub',
    },
    footer: {
      message: 'Mailnook, built with Laravel Go. Released under the MIT License.',
      copyright: 'Copyright © Wendell Adriel',
    },
  },
})
