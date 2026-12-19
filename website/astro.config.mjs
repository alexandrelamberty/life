// Life Suite's website (decision 0126): a landing page and the docs, built
// with Starlight and published on GitHub Pages under /life/.
import starlight from '@astrojs/starlight'
import { defineConfig } from 'astro/config'

const repo = 'https://github.com/alexandrelamberty/life'

export default defineConfig({
  site: 'https://alexandrelamberty.github.io',
  base: '/life',
  integrations: [
    starlight({
      title: 'Life Suite',
      description: 'Notes, tasks, calendar, journal, contacts, bookmarks and feeds: offline first, on your own server.',
      logo: { src: './src/assets/generated/logo.svg', alt: '' },
      favicon: '/favicon.svg',
      social: [{ icon: 'github', label: 'GitHub', href: repo }],
      customCss: ['@fontsource-variable/inter', '@fontsource-variable/jetbrains-mono', './src/styles/custom.css'],
      components: { Hero: './src/components/Hero.astro' },
      head: [
        { tag: 'meta', attrs: { property: 'og:image', content: 'https://alexandrelamberty.github.io/life/og.png' } },
        { tag: 'meta', attrs: { name: 'twitter:card', content: 'summary_large_image' } },
      ],
      lastUpdated: false,
      sidebar: [
        { label: 'Start here', items: [{ label: 'Features', slug: 'docs/features' }, { label: 'Setup', slug: 'docs/setup' }] },
        { label: 'Reference', items: [{ label: 'Configuration', slug: 'docs/configuration' }] },
        {
          label: 'Guides',
          items: [
            { label: 'Moving from Radicale', slug: 'docs/cutover' },
            { label: 'DAV clients', slug: 'docs/dav-clients' },
            { label: 'Translating', slug: 'docs/translating' },
          ],
        },
        {
          label: 'Project',
          items: [
            { label: 'Development', slug: 'docs/development' },
            { label: 'Changelog', slug: 'docs/changelog' },
            { label: 'Specification', link: `${repo}/blob/master/docs/SPEC.md`, attrs: { target: '_blank' } },
            { label: 'Decisions', link: `${repo}/tree/master/docs/decisions`, attrs: { target: '_blank' } },
          ],
        },
      ],
    }),
  ],
})
