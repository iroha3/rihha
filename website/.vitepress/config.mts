import { defineConfig } from 'vitepress'
import llmstxt from 'vitepress-plugin-llms'

// Project Pages uses /rihha/; override with BASE_PATH=/ for custom domains or Cloudflare Pages.
const base = (process.env.BASE_PATH || '/rihha/').replace(/\/?$/, '/')

export default defineConfig({
  base,
  lang: 'zh-CN',
  title: 'Rihha',
  description: '🍎 把异步杂活交给滴答看板与 pi，把注意力还给生活。极简 Go 单二进制人机异步协作胶水。',
  cleanUrls: true,
  lastUpdated: false,
  head: [
    ['link', { rel: 'icon', type: 'image/jpeg', href: `${base}avatar.jpg` }],
    ['meta', { name: 'theme-color', content: '#e8634c' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:locale', content: 'zh_CN' }],
    ['meta', { property: 'og:title', content: 'Rihha — Dida365 × Pi 极简异步协作系统' }],
    ['meta', { property: 'og:description', content: '把重复维护、调研、排查与异步杂活稳妥交给滴答看板，把注意力还给看书、休息与真正重要的事。' }],
  ],
  themeConfig: {
    logo: { src: '/avatar.jpg', width: 26, height: 26 },
    socialLinks: [
      { icon: 'github', link: 'https://github.com/iroha3/rihha' },
    ],

    nav: [
      { text: '首页', link: '/' },
      { text: '快速开始', link: '/guide/quick-start' },
      { text: '使用指南', link: '/guide/kanban-workflow' },
      { text: '参考手册', link: '/reference/cli' },
      { text: 'FAQ', link: '/guide/faq' },
    ],

    sidebar: [
      {
        text: '开始',
        items: [
          { text: '为什么做 Rihha？', link: '/guide/why-rihha' },
          { text: '60 秒快速开始', link: '/guide/quick-start' },
          { text: '安装与构建', link: '/guide/build' },
        ],
      },
      {
        text: '核心工作流',
        items: [
          { text: '看板协议与日常用法', link: '/guide/kanban-workflow' },
          { text: '多设备协作与子卡通信', link: '/guide/multi-device' },
          { text: '进阶：外部文档与协议定制', link: '/guide/external-docs' },
        ],
      },
      {
        text: '参考手册',
        items: [
          { text: '命令行参考 (CLI)', link: '/reference/cli' },
          { text: '配置文件参考 (config.json)', link: '/reference/config' },
          { text: '后台常驻与跨平台自启动', link: '/reference/service' },
        ],
      },
      {
        text: '更多',
        items: [
          { text: '小技巧 & Agent 友好说明', link: '/guide/tips-and-agents' },
          { text: '常见问题 (FAQ)', link: '/guide/faq' },
        ],
      },
    ],

    outline: {
      level: [2, 3],
      label: '本页目录',
    },

    docFooter: {
      prev: '上一篇',
      next: '下一篇',
    },

    returnToTopLabel: '回到顶部',
    sidebarMenuLabel: '菜单',
    darkModeSwitchLabel: '外观',

    footer: {
      copyright: 'AGPLv3 © 2026 iroha3. All rights reserved.',
    },

    search: {
      provider: 'local',
      options: {
        translations: {
          button: {
            buttonText: '搜索文档',
            buttonAriaLabel: '搜索文档',
          },
          modal: {
            noResultsText: '没有找到相关内容',
            resetButtonTitle: '清除查询条件',
            footer: {
              selectText: '选择',
              navigateText: '切换',
              closeText: '关闭',
            },
          },
        },
      },
    },
  },

  vite: {
    plugins: [llmstxt()],
  },
})
