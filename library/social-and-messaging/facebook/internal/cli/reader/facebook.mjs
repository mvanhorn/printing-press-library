#!/usr/bin/env node
import { readFileSync } from 'node:fs'
import { setTimeout as wait } from 'node:timers/promises'

const base = 'https://www.facebook.com'
const usage = `facebook groups search QUERY
facebook groups info GROUP
facebook groups feed GROUP
facebook posts search QUERY
facebook posts get POST_URL [--comments [--expand]]

GROUP accepts a group slug, numeric ID or group URL. POST_URL accepts a Facebook
post link or GROUP/POST_ID. Returns JSON from signed-in agent Chrome. Feed and
comments are a snapshot of what Facebook shows, possibly filtered or incomplete.
--expand clicks visible "View more comments" and "View replies" controls, up to 20.`

const maxClicks = 20

export function parse([area, action, value, ...args]) {
  const command = area + ' ' + action
  const flags = args.join(' ')
  const expand = command === 'posts get' && ['--comments --expand', '--expand --comments'].includes(flags)
  const comments = expand || (command === 'posts get' && flags === '--comments')
  if (!value?.trim() || value.startsWith('-') || (args.length && !comments)) throw Error(usage)
  if (command === 'groups search' || command === 'posts search') {
    const filter = area === 'posts' ? '&filters=' + readFileSync(new URL('fbfilter', import.meta.url), 'utf8').trim() : ''
    return { command, url: base + '/search/' + area + '/?q=' + encodeURIComponent(value.trim()) + filter }
  }
  let path = value
  if (value.startsWith('https://')) {
    const url = new URL(value)
    if (![base, 'https://facebook.com', 'https://m.facebook.com'].includes(url.origin) || url.username || url.password) throw Error('Expected a Facebook URL')
    if (command === 'posts get' && url.pathname === '/permalink.php') {
      const story = url.searchParams.get('story_fbid')
      const id = url.searchParams.get('id')
      if (story && /^[a-zA-Z0-9]+$/.test(story) && id && /^\d+$/.test(id)) {
        return {command, comments, expand, url: base + '/permalink.php?story_fbid=' + story + '&id=' + id}
      }
      throw Error('Invalid Facebook permalink')
    }
    path = url.pathname
  }
  const group = /^(?:\/groups\/)?([\w.-]+)\/?$/.exec(path)?.[1]
  if (group && !/^\.+$/.test(group) && ['groups info', 'groups feed'].includes(command)) {
    return { command, url: base + '/groups/' + group + (action === 'info' ? '/about/' : '/?sorting_setting=CHRONOLOGICAL') }
  }
  if (command === 'posts get') {
    const short = /^([\w.-]+)\/(\d+)$/.exec(path)
    if (short) path = '/groups/' + short[1] + '/posts/' + short[2]
    if (/^\/(?:groups\/)?[\w.-]+\/(?:posts|permalink)\/[\w-]+\/?$/.test(path) && !path.includes('/../') && !path.includes('/./')) {
      return { command, comments, expand, url: base + path.replace(/\/?$/, '/') }
    }
  }
  throw Error(usage)
}

// Serialized into the dedicated tab, so it cannot use anything outside its body.
// Only inspects rendered content. Clicks at most one comment or reply expander,
// and only when clickOn is still the current post.
function snapshot({command, comments, expand}, prepare, clickOn) {
  if (/^\/(login|checkpoint|challenge|two_step_verification)\b/.test(location.pathname) ||
      document.querySelector('input[type=password],iframe[src*="captcha"]')) {
    return {error: 'Facebook sign-in or verification required'}
  }
  if (!document.querySelector('[role=banner] [aria-label="Your profile"],[role=banner] [aria-label="Account, your profile"]')) return
  const main = document.querySelector('[role=main]')
  if (!main) return
  const clean = text => text.split('\n').map(s=>s.trim()).filter(s=>s && s !== 'Facebook' && s !== '·').join('\n')
  const links = node => [...node.querySelectorAll('a[href]')].filter(a => a.origin === location.origin)
  const feed = main.querySelector('[role=feed]')
  if (command === 'groups search' && feed) {
    const groups = []
    for (const card of feed.children) {
      const link = links(card).find(a => a.innerText.trim() && /^\/groups\/[\w.-]+\/?$/.test(a.pathname))
      if (link) groups.push({name:link.innerText.trim(),url:link.origin + link.pathname,summary:clean(card.innerText).split('\n')[1]})
    }
    if (groups.length) return {groups}
  }
  if (command === 'groups info' && /About this group/.test(main.innerText)) {
    const text = clean(main.innerText)
    return {name:text.split('\n')[0], about:text}
  }
  const message = node => node.querySelector('[data-ad-rendering-role=story_message],[data-ad-preview=message]')
  const body = node => clean(node.innerText).split('\n')
    .filter(line => !line.includes('\u034f')).join('\n')
  if (command === 'posts get') {
    const dialog = [...document.querySelectorAll('[role=dialog]')].find(d => /'s Post|’s Post/i.test(d.innerText))
    if (!dialog) return
    const text = message(dialog)?.innerText || body(dialog).split(/\n(?:Like|All reactions:|Most relevant|All comments|Newest)\n/)[0]
    const result = {text}
    if (comments) {
      result.comments = [...dialog.querySelectorAll('[role=article][aria-label]')]
        .filter(a => /^(Comment|Reply) by /i.test(a.ariaLabel))
        .map(a => ({label:a.ariaLabel, text:body(a)}))
      result.coverage = 'Visible comments only. Facebook may filter comments and collapse replies.'
    }
    if (expand) {
      const articles = [...dialog.querySelectorAll('[role=article][aria-label]')]
        .filter(a => /^(Comment|Reply) by /i.test(a.ariaLabel))
      // Equal text under different comment IDs is two comments, not a duplicate.
      const seen = new Set()
      result.comments = result.comments.filter((comment, i) => {
        const ids = links(articles[i]).map(a => new URL(a.href).searchParams)
          .map(q => q.get('reply_comment_id') ?? q.get('comment_id')).filter(Boolean)
        const key = JSON.stringify([comment.label, comment.text, ids])
        return !seen.has(key) && seen.add(key)
      })
      const more = /^(?:View|See) (?:more|previous|all|(?:all )?\d[\d,.]*K?(?: more| previous)?) (?:comments?|reply|replies)$/i
      const replied = /^.{1,100} replied ?· ?\d[\d,.]*K? (?:reply|replies)$/i
      const label = node => node.innerText.replace(/\s+/g, ' ').trim()
      const expands = text => more.test(text) || replied.test(text)
      const controls = [...dialog.querySelectorAll('[role=button]')].filter(b =>
        expands(label(b)) && (!b.getAttribute('aria-label') || expands(b.getAttribute('aria-label').trim())) &&
        !b.closest('a[href],form,[contenteditable=true],[aria-disabled=true]') &&
        !b.hasAttribute('aria-haspopup') && !b.hasAttribute('aria-pressed') &&
        !b.querySelector('a[href],[role=button]') && b.getClientRects().length > 0)
      // On permalink.php the post is named in the query, not the path.
      const path = location.pathname + (new URLSearchParams(location.search).get('story_fbid') ?? '')
      result.page = {
        path, rendered: articles.length, controls: controls.map(label),
        loading: dialog.querySelectorAll('[role=progressbar]').length, clicked: false
      }
      if (clickOn === path && controls.length) {
        controls[0].click()
        result.page.clicked = true
      }
    }
    return result
  }
  if (feed && ['groups feed','posts search'].includes(command)) {
    // Facebook replaces timestamp placeholders with permalinks on keyboard focus.
    if (prepare) {
      for (const a of links(feed)) {
        if (a.innerText.includes('\u034f')) a.dispatchEvent(new FocusEvent("focusin", {bubbles:true}))
      }
    }
    const posts = []
    for (const card of feed.children) {
      const text = message(card)?.innerText || body(card).split(/\n(?:Like|All reactions:|Most relevant|All comments|Newest)\n/)[0]
      if (text.length < 3) continue
      const anchors = links(card)
      const post = anchors.find(a => a.pathname === '/permalink.php' || /^\/(?:groups\/)?[\w.-]+\/(?:posts|permalink)\/[\w-]+\/?$/.test(a.pathname))
      const group = anchors.find(a => /^\/groups\/[\w.-]+\/?$/.test(a.pathname))
      posts.push({text, url: post?.href ?? null, group: group ? group.origin + group.pathname : null})
    }
    if (posts.length) return {posts}
  }
  if (/No results (found|for)|We didn't find any results/i.test(main.innerText) && command.endsWith('search')) {
    return command === 'groups search' ? {groups:[]} : {posts:[]}
  }
}

export function ruleEvidence(text) {
  const section = text.match(/^(?:Group rules from the admins|Rules from the admins)\s*\n([\s\S]+)/im)
  return {
    rules: section?.[1].trim() || null,
    rulesReference: text.split('\n').find(line => /\brules\b/i.test(line)) ?? null
  }
}

async function expandComments(request, read, current, pause) {
  const {path} = current.page
  const deadline = Date.now() + 120000
  const look = async clickOn => {
    const next = await read(snapshot, request, false, clickOn)
    if (next?.error) throw Error(next.error)
    if (next && next.page.path !== path) throw Error('Facebook left the post while expanding comments')
    return next
  }
  const state = page => JSON.stringify([page.rendered, page.controls])
  let clicks = 0
  let stopped
  while (!stopped) {
    if (!current.page.controls.length) { stopped = 'no-recognized-controls'; break }
    if (Date.now() >= deadline) { stopped = 'time-limit'; break }
    if (clicks === maxClicks) { stopped = 'click-limit'; break }
    const before = await look(path)
    if (!before) { stopped = 'post-not-visible'; break }
    current = before
    if (!before.page.clicked) continue
    clicks++
    // The control can vanish before its comments arrive. Wait for two equal reads.
    let previous
    let settled = false
    for (let i = 0; i < 12 && !settled; i++) {
      await pause(500)
      const next = await look()
      if (!next) continue
      current = next
      const now = state(next.page)
      settled = now !== state(before.page) && now === previous && next.page.loading <= before.page.loading
      previous = now
    }
    if (!settled) stopped = state(current.page) === state(before.page) ? 'no-progress' : 'still-loading'
  }
  const {page, ...result} = current
  return {
    ...result,
    coverage: 'Comments rendered after bounded expansion, not proof of a complete thread. Facebook may filter comments, load more on scroll, shorten long text or use controls this tool does not recognize.',
    expansion: {
      clicks, clickLimit: maxClicks, stopped, controlsLeft: page.controls.length,
      duplicatesRemoved: page.rendered - result.comments.length
    }
  }
}

export async function run(request, read, pause = wait) {
  for (let i = 0; i < 20; i++) {
    const result = await read(snapshot, request, true)
    if (result?.error) throw Error(result.error)
    if (result) {
      await pause(2200)
      let final = await read(snapshot, request, true)
      if (final?.error) throw Error(final.error)
      if (final) {
        if (request.expand) final = await expandComments(request, read, final, pause)
        if (final.about) Object.assign(final, ruleEvidence(final.about))
        for (const post of final.posts ?? []) {
          if (!post.url) continue
          try {
            post.url = parse(['posts','get',post.url]).url
          } catch {
            post.url = null
          }
        }
        return {command:request.command, url:request.url, ...final}
      }
    }
    await pause(500)
  }
  throw Error('No signed-in Facebook content confirmed. Check access, sign-in and page layout.')
}

if (import.meta.main) {
  try {
    const args = process.argv.slice(2)
    if (args.length === 1 && ['--help','-h'].includes(args[0])) console.log(usage)
    else {
      const request = parse(args)
      const {withPage} = await import('./market-browser.mjs')
      console.log(JSON.stringify(await withPage(request.url, read => run(request,read))))
    }
  } catch (error) {
    console.error(JSON.stringify({error:error.message}))
    process.exitCode = 1
  }
}
