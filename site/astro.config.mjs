import { readFileSync } from 'node:fs';
import react from '@astrojs/react';
import starlight from '@astrojs/starlight';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'astro/config';

const hostname = readFileSync(new URL('./public/CNAME', import.meta.url), 'utf8').trim();
const allowedHosts = ['ipgw-meta-dev.unbalancedcat.cn'];

export default defineConfig({
  site: `https://${hostname}`,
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
          items: ['guides/auth-methods', 'guides/network-and-reconnect', 'guides/devices-and-billing'],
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
