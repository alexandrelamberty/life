// Copies the docs into the website before each build (decision 0126): the
// Markdown in ../docs stays the only copy. Each page loses its "# Title"
// line to the front matter; links to another published page point at its
// page on the site, links to anything else in the repository at GitHub.
// Also writes the version the site shows and copies the pictures of ../docs/brand and ../docs/screenshots the
// landing page uses, and the favicon.
import { copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, normalize, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const site = join(dirname(fileURLToPath(import.meta.url)), '..')
const repo = join(site, '..')
const base = ''
const github = 'https://github.com/alexandrelamberty/life/blob/master'

// Repository path → slug on the site, with its sidebar label and description.
export const pages = [
  ['docs/features.md', 'features', 'Everything Life Suite does today, part by part'],
  ['docs/setup.md', 'setup', 'Installing, building and using the server, the CLI, the desktop and Android apps'],
  ['docs/configuration.md', 'configuration', 'Every setting of config.toml and lifed.toml, file locations and environment variables'],
  ['docs/cutover.md', 'cutover', 'Moving every device from Radicale to lifed'],
  ['docs/dav-compat.md', 'dav-clients', 'Checking CalDAV and CardDAV clients against lifed'],
  ['docs/translating.md', 'translating', 'Translating the apps into another language'],
  ['docs/development.md', 'development', 'Working on the code: layout, rules, tests, CI, releases'],
  ['CHANGELOG.md', 'changelog', 'What changed in each release'],
]
const slugOf = new Map(pages.map(([path, slug]) => [path, slug]))

const out = join(site, 'src/content/docs/docs')
rmSync(out, { recursive: true, force: true })
mkdirSync(out, { recursive: true })

/** rewrite points a link of the page at `from` at the site or at GitHub. */
function rewrite(target, from) {
  if (/^[a-z][a-z0-9+.-]*:/i.test(target) || target.startsWith('#') || target.startsWith('/')) return target
  const [path, hash] = target.split('#')
  const resolved = normalize(join(dirname(from), path)).replaceAll('\\', '/')
  const slug = slugOf.get(resolved)
  if (slug) return `${base}/docs/${slug}/${hash ? '#' + hash : ''}`
  return `${github}/${resolved}${hash ? '#' + hash : ''}`
}

for (const [path, slug, description] of pages) {
  const lines = readFileSync(join(repo, path), 'utf8').split('\n')
  const h1 = lines.findIndex((l) => l.startsWith('# '))
  const title = h1 >= 0 ? lines[h1].slice(2).trim() : slug
  if (h1 >= 0) lines.splice(h1, 1)
  let fence = null
  const body = lines.map((line) => {
    const f = line.match(/^\s*(```|~~~)/)
    if (f) {
      fence = fence === null ? f[1] : fence === f[1] ? null : fence
      return line
    }
    if (fence !== null) return line
    // Links outside code: [text](target) and ![alt](target), not in `inline code`.
    return line.split(/(`[^`]*`)/).map((part, i) =>
      i % 2 ? part : part.replace(/(\]\()([^)\s]+)(\))/g, (_, a, t, b) => a + rewrite(t, path) + b)).join('')
  })
  const front = ['---', `title: ${JSON.stringify(title)}`, `description: ${JSON.stringify(description)}`,
    `editUrl: ${JSON.stringify(`https://github.com/alexandrelamberty/life/edit/master/${path}`)}`, '---', '']
  writeFileSync(join(out, `${slug}.md`), front.concat(body).join('\n'))
}

// Pictures for the landing page, and the favicon.
const assets = join(site, 'src/assets/generated')
rmSync(assets, { recursive: true, force: true })
mkdirSync(assets, { recursive: true })
for (const theme of ['light', 'dark']) {
  for (const name of ['hero', 'ecosystem', 'sync']) copyFileSync(join(repo, `docs/brand/${name}-${theme}.png`), join(assets, `${name}-${theme}.png`))
  for (const name of ['today', 'tasks', 'calendar', 'notes', 'journal', 'bookmarks', 'feeds', 'phone-today', 'phone-calendar', 'phone-items'])
    copyFileSync(join(repo, `docs/screenshots/${name}-${theme}.png`), join(assets, `${name}-${theme}.png`))
}
mkdirSync(join(site, 'public'), { recursive: true })
copyFileSync(join(repo, 'docs/brand/icon-small.svg'), join(site, 'public/favicon.svg'))
copyFileSync(join(repo, 'docs/brand/icon.svg'), join(assets, 'logo.svg'))
copyFileSync(join(repo, 'docs/brand/social-preview.png'), join(site, 'public/og.png'))
// The version the site shows (the hero's pill, the header): the newest
// release in CHANGELOG.md, "preview" while it is unreleased.
const head = readFileSync(join(repo, 'CHANGELOG.md'), 'utf8').match(/^## v(\d+)\.(\d+)\.\d+\b.*?(\(unreleased\))?$/m)
if (!head) throw new Error('CHANGELOG.md: no "## vX.Y.Z" heading')
const version = { label: `v${head[1]}.${head[2]}${head[3] ? ' preview' : ''}` }
writeFileSync(join(assets, 'version.json'), JSON.stringify(version) + '\n')
console.log(`synced ${pages.length} pages from ${relative(process.cwd(), repo) || '.'}`)
