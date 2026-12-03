#!/usr/bin/env node
/**
 * Zero-dependency static documentation site generator for EAM-Agent.
 * Converts canonical Markdown docs into styled static HTML pages suitable for
 * deployment under https://feng-h.github.io/eam-agent/manual/.
 */
import fs from 'node:fs'
import path from 'node:path'
import { execSync } from 'node:child_process'

const repoRoot = path.resolve(import.meta.dirname, '..')
const outDir = path.resolve(process.argv[2] || path.join(repoRoot, 'dist-docs-site', 'manual'))

const DOCS = [
  { src: 'docs/OPERATIONS_MANUAL.md', out: 'index.html', title: '系统操作手册', nav: true, group: '核心手册' },
  { src: 'docs/API_REFERENCE.md', out: 'api.html', title: 'API 参考', nav: true, group: '核心手册' },
  { src: 'docs/DEPLOYMENT.md', out: 'deployment.html', title: '部署与运维', nav: true, group: '核心手册' },
  { src: 'docs/AGENT_INTEGRATION.md', out: 'agent-integration.html', title: 'Agent 集成', nav: true, group: 'AI 与扩展' },
  { src: 'docs/MCP_GUIDE.md', out: 'mcp.html', title: 'MCP 接入指南', nav: false, group: 'AI 与扩展' },
  { src: 'docs/AGENT_ARCHITECTURE.md', out: 'agent-architecture.html', title: 'Agent 架构', nav: false, group: 'AI 与扩展' },
  { src: 'docs/ROADMAP.md', out: 'roadmap.html', title: '演进路线图', nav: false, group: '项目治理' },
  { src: 'docs/KNOWN_ISSUES.md', out: 'known-issues.html', title: '已知问题', nav: false, group: '项目治理' },
  { src: 'CHANGELOG.md', out: 'changelog.html', title: '变更日志', nav: true, group: '项目治理' },
  { src: 'GLOSSARY.md', out: 'glossary.html', title: '领域术语表', nav: false, group: '项目治理' },
  { src: 'docs/EXCAVATOR_DEMO.md', out: 'excavator.html', title: '挖机产线 Demo', nav: false, group: '项目治理' },
  { src: 'docs/adr/0001-eam-scope-not-mes.md', out: 'adr-0001.html', title: 'ADR-0001 范围边界', nav: false, group: '架构决策' },
  { src: 'docs/adr/0002-equipment-lifecycle-and-agent-proposals.md', out: 'adr-0002.html', title: 'ADR-0002 双状态与提案', nav: false, group: '架构决策' },
  { src: 'README.md', out: 'readme.html', title: '项目总览 (README)', nav: false, group: '项目治理' },
]

const srcToOut = new Map(DOCS.map((d) => [d.src, d.out]))

function gitMeta() {
  let sha = 'unknown'
  let date = new Date().toISOString().slice(0, 10)
  try {
    sha = execSync('git rev-parse --short HEAD', { cwd: repoRoot, encoding: 'utf8' }).trim()
    date = execSync('git show -s --format=%cs HEAD', { cwd: repoRoot, encoding: 'utf8' }).trim()
  } catch {
    // Fallback when running outside git checkout
  }
  return { sha, date }
}

function escapeHtml(str) {
  return str
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function slugify(text, seen) {
  // Match GitHub heading anchors closely: lowercase ASCII, keep CJK/digits/spaces->hyphens.
  const base = text
    .replace(/[`*_~[\]()]/g, '')
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-') || 'section'
  const count = seen.get(base) || 0
  seen.set(base, count + 1)
  return count === 0 ? base : `${base}-${count}`
}

function resolveDocLink(href, currentSrc) {
  if (/^(https?:|mailto:|tel:|#)/i.test(href)) {
    return href
  }
  const [rawPath, hashPart] = href.split('#')
  const hash = hashPart ? `#${hashPart}` : ''
  const cleanRel = rawPath.replace(/^\.\//, '')
  const resolvedPosix = path.posix.normalize(
    path.posix.join(path.posix.dirname(currentSrc), rawPath)
  )

  if (srcToOut.has(resolvedPosix)) {
    return srcToOut.get(resolvedPosix) + hash
  }
  if (srcToOut.has(cleanRel)) {
    return srcToOut.get(cleanRel) + hash
  }
  // Point local image assets in docs/ to copied assets folder
  if (/\.(png|jpg|jpeg|gif|svg|webp)$/i.test(resolvedPosix)) {
    return `assets/${path.posix.basename(resolvedPosix)}`
  }
  // Other repo files (e.g. LICENSE, code files) open directly on GitHub main branch
  return `https://github.com/Feng-H/EAM-Agent/blob/main/${resolvedPosix}${hash}`
}

function renderInline(text, currentSrc) {
  // Preserve inline code spans first so markers inside backticks are not touched.
  const codeTokens = []
  let s = text.replace(/`([^`]+)`/g, (_, code) => {
    const idx = codeTokens.length
    codeTokens.push(`<code>${escapeHtml(code)}</code>`)
    return `\u0000CODE${idx}\u0000`
  })

  // Images: ![alt](src)
  const linkTokens = []
  s = s.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (_, alt, src) => {
    const resolved = resolveDocLink(src, currentSrc)
    const idx = linkTokens.length
    linkTokens.push(`<img src="${escapeHtml(resolved)}" alt="${escapeHtml(alt)}" loading="lazy">`)
    return `\u0000LINK${idx}\u0000`
  })

  // Links: [text](url)
  s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, label, url) => {
    const resolved = resolveDocLink(url.trim(), currentSrc)
    const external = /^https?:\/\//i.test(resolved)
    const attrs = external ? ' target="_blank" rel="noopener"' : ''
    const idx = linkTokens.length
    linkTokens.push(`<a href="${escapeHtml(resolved)}"${attrs}>${renderInlineBasic(label)}</a>`)
    return `\u0000LINK${idx}\u0000`
  })

  s = renderInlineBasic(s)
  s = s.replace(/\u0000LINK(\d+)\u0000/g, (_, i) => linkTokens[Number(i)])
  s = s.replace(/\u0000CODE(\d+)\u0000/g, (_, i) => codeTokens[Number(i)])
  return s
}

function renderInlineBasic(text) {
  let s = escapeHtml(text)
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  s = s.replace(/\*([^*\n]+)\*/g, '<em>$1</em>')
  return s
}

function parseTableRow(line) {
  let trimmed = line.trim()
  if (trimmed.startsWith('|')) trimmed = trimmed.slice(1)
  if (trimmed.endsWith('|')) trimmed = trimmed.slice(0, -1)
  return trimmed.split('|').map((cell) => cell.trim())
}

function isTableSeparator(line) {
  return /^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)+\|?\s*$/.test(line)
}

function markdownToHtml(md, currentSrc) {
  const lines = md.replace(/\r\n/g, '\n').split('\n')
  const out = []
  const toc = []
  const seenSlugs = new Map()
  let docTitle = ''

  let i = 0
  while (i < lines.length) {
    const line = lines[i]

    // Fenced code block
    const fenceMatch = line.match(/^```([\w-]*)\s*$/)
    if (fenceMatch) {
      const lang = fenceMatch[1] || ''
      const buf = []
      i++
      while (i < lines.length && !lines[i].match(/^```\s*$/)) {
        buf.push(lines[i])
        i++
      }
      i++
      const langBadge = lang ? `<span class="code-lang">${escapeHtml(lang)}</span>` : ''
      out.push(`<div class="code-wrap">${langBadge}<pre><code>${escapeHtml(buf.join('\n'))}</code></pre></div>`)
      continue
    }

    // Blank line
    if (!line.trim()) {
      i++
      continue
    }

    // Horizontal rule
    if (/^\s*([-*_])\1{2,}\s*$/.test(line)) {
      out.push('<hr>')
      i++
      continue
    }

    // Heading
    const headingMatch = line.match(/^(#{1,4})\s+(.+?)\s*$/)
    if (headingMatch) {
      const level = headingMatch[1].length
      const raw = headingMatch[2].replace(/\s+#*$/, '')
      const id = slugify(raw, seenSlugs)
      if (level === 1 && !docTitle) docTitle = raw
      if (level === 2 || level === 3) {
        toc.push({ level, id, text: raw.replace(/[`*_]/g, '') })
      }
      out.push(`<h${level} id="${escapeHtml(id)}"><a class="anchor" href="#${escapeHtml(id)}" aria-hidden="true">#</a>${renderInline(raw, currentSrc)}</h${level}>`)
      i++
      continue
    }

    // Table
    if (line.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const headers = parseTableRow(line)
      i += 2
      const rows = []
      while (i < lines.length && lines[i].includes('|') && lines[i].trim() !== '') {
        rows.push(parseTableRow(lines[i]))
        i++
      }
      const thead = `<thead><tr>${headers.map((h) => `<th>${renderInline(h, currentSrc)}</th>`).join('')}</tr></thead>`
      const tbody = `<tbody>${rows
        .map((r) => `<tr>${headers.map((_, idx) => `<td>${renderInline(r[idx] ?? '', currentSrc)}</td>`).join('')}</tr>`)
        .join('')}</tbody>`
      out.push(`<div class="table-wrap"><table>${thead}${tbody}</table></div>`)
      continue
    }

    // Blockquote
    if (line.trimStart().startsWith('>')) {
      const quoteLines = []
      while (i < lines.length && lines[i].trimStart().startsWith('>')) {
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ''))
        i++
      }
      out.push(`<blockquote>${quoteLines.map((l) => (l.trim() ? `<p>${renderInline(l, currentSrc)}</p>` : '')).join('')}</blockquote>`)
      continue
    }

    // Lists (-, *, 1.)
    const ulMatch = line.match(/^(\s*)[-*]\s+(.*)$/)
    const olMatch = line.match(/^(\s*)\d+\.\s+(.*)$/)
    if (ulMatch || olMatch) {
      const ordered = Boolean(olMatch)
      const tag = ordered ? 'ol' : 'ul'
      const items = []
      while (i < lines.length) {
        const cur = lines[i]
        const m = ordered ? cur.match(/^\s*\d+\.\s+(.*)$/) : cur.match(/^\s*[-*]\s+(.*)$/)
        if (!m) break
        let text = m[1]
        i++
        while (
          i < lines.length &&
          lines[i].trim() !== '' &&
          !/^\s*([-*]|\d+\.)\s+/.test(lines[i]) &&
          !/^\s*(#{1,4}\s|>|```|\|)/.test(lines[i])
        ) {
          text += ' ' + lines[i].trim()
          i++
        }
        items.push(`<li>${renderInline(text, currentSrc)}</li>`)
      }
      out.push(`<${tag}>${items.join('')}</${tag}>`)
      continue
    }

    // Paragraph
    const para = []
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !/^\s*(#{1,4}\s|>|```|[-*_]{3,}\s*$|[-*]\s+|\d+\.\s+)/.test(lines[i]) &&
      !(lines[i].includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1]))
    ) {
      para.push(lines[i].trim())
      i++
    }
    out.push(`<p>${renderInline(para.join(' '), currentSrc)}</p>`)
  }

  return { html: out.join('\n'), toc, docTitle }
}

function buildCss() {
  return `:root{
  --canvas:#F5F4ED;--paper:#FAF9F5;--ink:#1B365D;--carbon:#2D3748;--muted:#718096;
  --border:#e4e1d6;--accent:#E8753A;--serif:"Charter","Songti SC","Noto Serif SC",serif;
  --sans:"Inter","PingFang SC","Microsoft YaHei",sans-serif;--mono:"JetBrains Mono",ui-monospace,Menlo,monospace;
}
*,*::before,*::after{box-sizing:border-box;margin:0;padding:0}
html{scroll-behavior:smooth;scroll-padding-top:4.5rem}
body{background:var(--canvas);color:var(--carbon);font-family:var(--sans);line-height:1.75;-webkit-font-smoothing:antialiased}
a{color:var(--ink);text-decoration:none}
code,pre{font-family:var(--mono)}
.nav{position:sticky;top:0;z-index:50;background:rgba(245,244,237,.95);backdrop-filter:blur(10px);border-bottom:1px solid var(--border)}
.nav-inner{max-width:1280px;margin:auto;padding:.8rem 1.5rem;display:flex;align-items:center;gap:1.1rem;flex-wrap:wrap}
.brand{font-family:var(--serif);color:var(--ink);font-size:1rem;font-weight:600;white-space:nowrap}
.brand a:hover{text-decoration:underline}
.tabs{display:flex;gap:.95rem;flex-wrap:wrap;font-size:.82rem;color:var(--muted)}
.tabs a{color:var(--muted);padding-bottom:2px;border-bottom:2px solid transparent}
.tabs a:hover,.tabs a.active{color:var(--ink);border-bottom-color:var(--accent)}
.spacer{flex:1}
.guide-link{font-size:.8rem;color:var(--accent);font-weight:600;border:1px solid var(--border);background:var(--paper);padding:.3rem .65rem;border-radius:4px}
.guide-link:hover{border-color:var(--accent)}
.shell{max-width:1280px;margin:0 auto;padding:2rem 1.5rem 4rem;display:grid;grid-template-columns:240px minmax(0,1fr);gap:2.2rem;align-items:start}
@media(max-width:960px){.shell{grid-template-columns:1fr;gap:1.4rem}}
.sidebar{position:sticky;top:4.5rem;background:var(--paper);border:1px solid var(--border);border-radius:8px;padding:1.1rem 1rem;max-height:calc(100vh - 5.5rem);overflow:auto;font-size:.82rem}
@media(max-width:960px){.sidebar{position:static;max-height:none}}
.side-group{margin-bottom:1.1rem}
.side-group:last-child{margin-bottom:0}
.side-title{font-family:var(--mono);font-size:.68rem;letter-spacing:.12em;text-transform:uppercase;color:var(--accent);margin-bottom:.4rem}
.side-links{display:flex;flex-direction:column;gap:.2rem}
.side-links a{padding:.28rem .45rem;border-radius:4px;color:var(--muted)}
.side-links a:hover{color:var(--ink);background:rgba(27,54,93,.06)}
.side-links a.active{color:var(--ink);background:rgba(232,117,58,.12);font-weight:600}
.toc-list{display:flex;flex-direction:column;gap:.18rem;border-left:1px solid var(--border);padding-left:.6rem;margin-top:.35rem}
.toc-list a{color:var(--muted);font-size:.78rem;line-height:1.4;padding:.15rem 0}
.toc-list a.lvl-3{padding-left:.75rem;font-size:.74rem}
.toc-list a:hover{color:var(--ink)}
.doc{background:var(--paper);border:1px solid var(--border);border-radius:8px;padding:2.2rem 2.4rem;min-width:0}
@media(max-width:640px){.doc{padding:1.4rem 1.1rem}}
.doc-meta{display:flex;flex-wrap:wrap;gap:.5rem;margin-bottom:1.2rem;font-family:var(--mono);font-size:.72rem;color:var(--muted)}
.doc-meta span{background:var(--canvas);border:1px solid var(--border);padding:.18rem .5rem;border-radius:4px}
.doc h1{font-family:var(--serif);font-size:clamp(1.75rem,3vw,2.35rem);color:var(--ink);line-height:1.25;margin-bottom:1rem;padding-bottom:.75rem;border-bottom:1px solid var(--border)}
.doc h2{font-family:var(--serif);font-size:1.4rem;color:var(--ink);margin:2.2rem 0 .8rem;padding-top:.4rem;border-top:1px solid var(--border)}
.doc h3{font-size:1.08rem;color:var(--ink);margin:1.5rem 0 .5rem}
.doc h4{font-size:.96rem;color:var(--ink);margin:1.2rem 0 .4rem}
.anchor{opacity:0;margin-right:.35rem;color:var(--accent);font-weight:400;text-decoration:none}
.doc h1:hover .anchor,.doc h2:hover .anchor,.doc h3:hover .anchor{opacity:1}
.doc p{margin:.75rem 0;color:var(--carbon)}
.doc p a,.doc li a,.doc td a,.doc blockquote a{color:var(--accent);border-bottom:1px solid rgba(232,117,58,.4)}
.doc p a:hover,.doc li a:hover,.doc td a:hover{border-bottom-color:var(--accent)}
.doc ul,.doc ol{margin:.75rem 0 .9rem 1.45rem}
.doc li{margin:.28rem 0}
.doc code{font-size:.84em;background:rgba(27,54,93,.07);color:var(--ink);padding:.12rem .35rem;border-radius:3px}
.code-wrap{position:relative;margin:1rem 0}
.code-lang{position:absolute;top:.45rem;right:.7rem;font-family:var(--mono);font-size:.66rem;color:#8ba9cc;text-transform:uppercase}
.doc pre{background:var(--ink);color:#dce8f6;padding:1.05rem 1.2rem;border-radius:6px;overflow:auto;font-size:.8rem;line-height:1.65}
.doc pre code{background:transparent;color:inherit;padding:0}
.table-wrap{overflow-x:auto;margin:1rem 0}
.doc table{width:100%;border-collapse:collapse;font-size:.86rem;background:#fff;border:1px solid var(--border)}
.doc th,.doc td{text-align:left;padding:.58rem .75rem;border-bottom:1px solid var(--border);border-right:1px solid var(--border)}
.doc th{background:var(--canvas);color:var(--ink);font-weight:600}
.doc blockquote{border-left:3px solid var(--accent);background:#fff7f1;padding:.75rem 1rem;margin:1rem 0;border-radius:0 4px 4px 0}
.doc blockquote p{margin:.2rem 0;font-size:.9rem}
.doc hr{border:0;border-top:1px solid var(--border);margin:2rem 0}
.doc img{max-width:100%;border:1px solid var(--border);border-radius:6px;margin:.8rem 0}
.footer{max-width:1280px;margin:0 auto;padding:0 1.5rem 2.5rem;font-size:.78rem;color:var(--muted);display:flex;justify-content:space-between;flex-wrap:wrap;gap:.8rem}
`
}

function renderPage(doc, meta) {
  const mdPath = path.join(repoRoot, doc.src)
  const raw = fs.readFileSync(mdPath, 'utf8')
  const { html, toc, docTitle } = markdownToHtml(raw, doc.src)
  const pageTitle = `${doc.title} · EAM-Agent 在线手册`

  const topTabs = DOCS.filter((d) => d.nav)
    .map((d) => `<a class="${d.out === doc.out ? 'active' : ''}" href="${d.out}">${escapeHtml(d.title)}</a>`)
    .join('')

  const groups = new Map()
  for (const d of DOCS) {
    if (!groups.has(d.group)) groups.set(d.group, [])
    groups.get(d.group).push(d)
  }

  const sideGroupsHtml = Array.from(groups.entries())
    .map(([group, list]) => {
      const links = list
        .map((d) => `<a class="${d.out === doc.out ? 'active' : ''}" href="${d.out}">${escapeHtml(d.title)}</a>`)
        .join('')
      return `<div class="side-group"><div class="side-title">${escapeHtml(group)}</div><div class="side-links">${links}</div></div>`
    })
    .join('')

  const tocHtml = toc.length
    ? `<div class="side-group"><div class="side-title">本页目录</div><div class="toc-list">${toc
        .map((t) => `<a class="lvl-${t.level}" href="#${escapeHtml(t.id)}">${escapeHtml(t.text)}</a>`)
        .join('')}</div></div>`
    : ''

  return `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>${escapeHtml(pageTitle)}</title>
<meta name="description" content="${escapeHtml(docTitle || doc.title)} · EAM-Agent 自动化同步在线操作手册">
<link rel="stylesheet" href="manual.css">
</head>
<body>
<nav class="nav"><div class="nav-inner">
  <div class="brand"><a href="../">EAM-Agent</a> / 在线手册</div>
  <div class="tabs">${topTabs}</div>
  <div class="spacer"></div>
  <a class="guide-link" href="../guide/">图文截图指南 →</a>
</div></nav>
<div class="shell">
  <aside class="sidebar">
    ${sideGroupsHtml}
    ${tocHtml}
  </aside>
  <main class="doc">
    <div class="doc-meta">
      <span>源码：${escapeHtml(doc.src)}</span>
      <span>同步提交：${escapeHtml(meta.sha)}（${escapeHtml(meta.date)}）</span>
    </div>
    ${html}
  </main>
</div>
<footer class="footer">
  <span>EAM-Agent 在线手册 · 由 GitHub Actions 从主仓 docs/ 自动构建部署</span>
  <span><a href="https://github.com/Feng-H/EAM-Agent/blob/main/${escapeHtml(doc.src)}" target="_blank" rel="noopener">在 GitHub 查看原文</a> · <a href="#">回到顶部 ↑</a></span>
</footer>
</body>
</html>
`
}

function copyImageAssets() {
  const assetsDir = path.join(outDir, 'assets')
  const docsDir = path.join(repoRoot, 'docs')
  const entries = fs.readdirSync(docsDir, { withFileTypes: true })
  const images = entries.filter((e) => e.isFile() && /\.(png|jpg|jpeg|gif|svg|webp)$/i.test(e.name))
  if (images.length > 0) {
    fs.mkdirSync(assetsDir, { recursive: true })
    for (const img of images) {
      fs.copyFileSync(path.join(docsDir, img.name), path.join(assetsDir, img.name))
    }
  }
}

function main() {
  fs.rmSync(outDir, { recursive: true, force: true })
  fs.mkdirSync(outDir, { recursive: true })

  const meta = gitMeta()
  fs.writeFileSync(path.join(outDir, 'manual.css'), buildCss(), 'utf8')
  copyImageAssets()

  const manifest = []
  for (const doc of DOCS) {
    const html = renderPage(doc, meta)
    fs.writeFileSync(path.join(outDir, doc.out), html, 'utf8')
    manifest.push({ src: doc.src, out: doc.out, title: doc.title, group: doc.group })
  }
  fs.writeFileSync(
    path.join(outDir, 'manifest.json'),
    JSON.stringify({ ...meta, pages: manifest }, null, 2) + '\n',
    'utf8'
  )
  console.log(`Built ${DOCS.length} docs pages to ${outDir} (commit ${meta.sha})`)
}

main()
