import { readFileSync } from 'node:fs';
import react from '@astrojs/react';
import starlight from '@astrojs/starlight';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'astro/config';

const site = readFileSync(new URL('../internal/webui/website.txt', import.meta.url), 'utf8').trim();
const allowedHosts = ['ipgw-meta-dev.unbalancedcat.cn'];

export default defineConfig({
  site,
  server: { allowedHosts },
  integrations: [
    react(),
    starlight({
      title: 'IPGW-Meta',
      description: '东北大学非官方、跨平台校园网客户端（桌面 GUI / NAS WebUI / CLI）与 Go SDK',
      defaultLocale: 'root',
      disable404Route: true,
      locales: { root: { label: '简体中文', lang: 'zh-CN' } },
      logo: { src: './src/assets/logo.png', alt: 'IPGW-Meta' },
      favicon: '/favicon.png',
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/UnbalancedCat/ipgw-meta' }],
      customCss: ['./src/styles/custom.css'],
      components: {
        Header: './src/components/landing/Header.astro',
        PageFrame: './src/components/Frame.astro',
        TwoColumnContent: './src/components/Content.astro',
      },
      sidebar: [
        {
          label: '快速开始',
          items: [
            'getting-started/desktop-gui',
            'getting-started/web-docker',
            'getting-started/cli',
            'getting-started/migration',
          ],
        },
        {
          label: '使用指南',
          items: ['guides/auth-methods', 'guides/network-and-reconnect', 'guides/devices-and-billing',
            'guides/verify', 'guides/proxy', 'guides/security', 'guides/web-service', 'guides/upgrade-020'],
        },
        {
          label: '命令行 CLI',
          items: ['cli/overview', 'cli/start', 'cli/commands', 'cli/login', 'cli/profiles', 'cli/sessions', 'cli/account', 'cli/network', 'cli/keepalive', 'cli/update', 'cli/legacy'],
        },
        {
          label: '开发者参考',
          items: ['developer/overview', 'developer/sdk', 'developer/json', 'developer/http', 'developer/events', 'developer/errors'],
        },
        'faq',
        'changelog',
      ],
    }),
  ],
  vite: {
    plugins: [tailwindcss()],
    server: { allowedHosts },
    preview: { allowedHosts },
  },
});
