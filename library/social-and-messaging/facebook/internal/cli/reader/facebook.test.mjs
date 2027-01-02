import assert from 'node:assert/strict'
import test from 'node:test'
import vm from 'node:vm'
import {parse, run, ruleEvidence} from './facebook.mjs'

test('group URLs, slugs and post links point to Facebook without tracking parameters', () => {
  const base = 'https://www.facebook.com'
  assert.equal(parse(['groups','info','wpnontech']).url, base + '/groups/wpnontech/about/')
  assert.equal(parse(['groups','feed',base + '/groups/123/?ref=test']).url, base + '/groups/123/?sorting_setting=CHRONOLOGICAL')
  const post = parse(['posts','get','abc/234','--comments'])
  assert.equal(post.comments, true)
  assert.equal(post.url, base + '/groups/abc/posts/234/')
  assert.equal(parse(['posts','get',post.url + '?ref=test']).url, post.url)
})

test('query text cannot change the route or inject search settings', () => {
  for (const area of ['groups', 'posts']) {
    const q = 'help? &x=/logout'
    const url = new URL(parse([area, 'search', q]).url)
    assert.equal(url.searchParams.get('q'), q)
    assert.equal(url.searchParams.has('x'), false)
  }
})

test('rejects unrelated hosts, non-post URLs, extra flags and write operations', () => {
  for (const args of [
    ['groups','join','abc'], ['groups','info','..'], ['groups','feed','1','--submit'],
    ['posts','get','https://www.facebook.com.evil.test/groups/g/posts/123/'],
    ['posts','get','https://www.facebook.com/logout'], ['posts','search',' '],
    ['posts','get','1/2','--comments','--submit'],
  ]) assert.throws(() => parse(args))
})

test('stop immediately at verification, without returning an empty list', async () => {
  let calls = 0
  await assert.rejects(run(parse(['groups','info','123']), async () => {
    calls++
    return {error:'verification required'}
  }), /verification required/)
  assert.equal(calls,1)
})

test('permalink keeps only the account and story identifiers', () => {
  const url = 'https://www.facebook.com/permalink.php?story_fbid=pfbidAB23&id=123'
  assert.equal(parse(['posts','get',url + '&ref=tracking']).url, url)
  assert.throws(() => parse(['posts','get',url.replace('id=123','id=bad')]))
})

test('a rules reminder is not evidence of the admin rules', () => {
  assert.deepEqual(ruleEvidence('Read the rules'), {rules:null, rulesReference:'Read the rules'})
  assert.equal(ruleEvidence('Group rules from the admins\nNo advertising').rules, 'No advertising')
  assert.equal(ruleEvidence('Rules from the admins\n').rules, null)
})

// Runs the serialized function in an empty realm, as Chrome does, over a small fake post.
function fakePost({comments = [], controls = [], onClick = () => {}} = {}) {
  const page = {comments, controls, clicked: [], loading: 0, path: '/groups/abc/posts/234/', signedOut: false}
  const article = c => ({
    ariaLabel: c.label, innerText: c.text,
    querySelectorAll: () => c.id ? [{origin: 'https://www.facebook.com', href: 'https://www.facebook.com/x?comment_id=' + c.id}] : []
  })
  const button = c => ({
    innerText: c.text,
    getAttribute: name => c.attrs?.[name] ?? null,
    hasAttribute: name => name in (c.attrs ?? {}),
    closest: () => c.unsafeParent ? {} : null,
    querySelector: () => null,
    getClientRects: () => c.hidden ? [] : [{}],
    click: () => { page.clicked.push(c.text); onClick(page, c) }
  })
  const dialog = {
    innerText: "Ana's Post",
    querySelector: () => ({innerText: 'Post text'}),
    querySelectorAll: selector => selector.startsWith('[role=article]') ? page.comments.map(article)
      : selector === '[role=button]' ? page.controls.map(button)
      : Array(page.loading).fill({})
  }
  const document = {
    querySelector: selector => selector.startsWith('input') ? (page.signedOut ? {} : null) : {querySelector: () => null},
    querySelectorAll: () => [dialog]
  }
  const read = async (fn, ...args) => {
    const location = {pathname: page.path, search: page.search ?? '', origin: 'https://www.facebook.com'}
    const json = vm.runInNewContext('JSON.stringify((' + fn + ')(...' + JSON.stringify(args) + '))', {document, location, URL, URLSearchParams})
    return json && JSON.parse(json)
  }
  const get = (...flags) => run(parse(['posts','get','abc/234',...flags]), read, async () => page.tick?.())
  return {page, get}
}
const comment = (n, id = n) => ({label: 'Comment by Ana 1 day ago', text: 'Text ' + n, id})

test('expansion is opt-in and needs --comments', async () => {
  assert.equal(parse(['posts','get','a/1','--comments']).expand, false)
  assert.equal(parse(['posts','get','a/1','--expand','--comments']).expand, true)
  for (const args of [['posts','get','a/1','--expand'], ['posts','get','a/1','--comments','--expand','--expand'],
    ['groups','feed','a','--comments','--expand']]) assert.throws(() => parse(args))
  const {page, get} = fakePost({comments: [comment(1)], controls: [{text: 'View more comments'}]})
  const result = await get('--comments')
  assert.deepEqual(page.clicked, [])
  assert.deepEqual(Object.keys(result), ['command','url','text','comments','coverage'])
})

test('expands comments and replies until no control is left', async () => {
  const {page, get} = fakePost({
    comments: [comment(1)],
    controls: [{text: 'View all 2 replies'}, {text: 'Bo replied\n·\n1 reply'}, {text: 'View 3 more comments'}],
    onClick: (page, c) => {
      page.controls = page.controls.filter(x => x !== c)
      page.comments = [...page.comments, comment(page.comments.length + 1)]
    }
  })
  const result = await get('--comments','--expand')
  assert.equal(page.clicked.length, 3)
  assert.equal(result.comments.length, 4)
  assert.deepEqual(result.expansion, {clicks:3, clickLimit:20, stopped:'no-recognized-controls', controlsLeft:0, duplicatesRemoved:0})
  assert.equal('page' in result, false)
})

test('never clicks other, disguised, linked or hidden controls', async () => {
  const text = 'View more comments'
  const {page, get} = fakePost({controls: [
    ...['Like','Reply','Share','Join group','Send','Comment','Hide replies','Most relevant','See more','View more comments and join'].map(text => ({text})),
    {text, attrs: {'aria-label': 'Like'}}, {text, attrs: {'aria-haspopup': 'menu'}},
    {text, attrs: {'aria-pressed': 'false'}}, {text, unsafeParent: true}, {text, hidden: true}
  ]})
  const result = await get('--comments','--expand')
  assert.deepEqual(page.clicked, [])
  assert.equal(result.expansion.stopped, 'no-recognized-controls')
})

test('stops at the click limit and reports the control that is left', async () => {
  const {page, get} = fakePost({
    controls: [{text: 'View more comments'}],
    onClick: page => { page.comments = [...page.comments, comment(page.comments.length + 1)] }
  })
  const {expansion} = await get('--comments','--expand')
  assert.equal(page.clicked.length, 20)
  assert.equal(expansion.stopped, 'click-limit')
  assert.equal(expansion.controlsLeft, 1)
})

test('a control that does nothing is clicked once', async () => {
  const {page, get} = fakePost({controls: [{text: 'View more comments'}]})
  assert.equal((await get('--comments','--expand')).expansion.stopped, 'no-progress')
  assert.equal(page.clicked.length, 1)
})

test('waits for comments that arrive after their control disappears', async () => {
  const {get} = fakePost({controls: [{text: 'View 1 reply'}], onClick: page => {
    page.controls = []
    page.loading = 1
    let ticks = 0
    page.tick = () => { if (++ticks === 5) { page.loading = 0; page.comments = [comment(1)] } }
  }})
  assert.equal((await get('--comments','--expand')).comments.length, 1)
})

test('removes repeated renders but keeps equal text under another comment ID', async () => {
  const {get} = fakePost({comments: [comment(1), comment(1), comment(1, 'other')]})
  const result = await get('--comments','--expand')
  assert.equal(result.comments.length, 2)
  assert.equal(result.expansion.duplicatesRemoved, 1)
})

test('expansion fails if the click leaves the post or meets verification', async () => {
  const controls = [{text: 'View more comments'}]
  const left = fakePost({controls, onClick: page => { page.path = '/groups/other/' }})
  await assert.rejects(left.get('--comments','--expand'), /left the post/)
  const otherStory = fakePost({controls, onClick: page => { page.search = '?story_fbid=2&id=1' }})
  otherStory.page.path = '/permalink.php'
  otherStory.page.search = '?story_fbid=1&id=1'
  await assert.rejects(otherStory.get('--comments','--expand'), /left the post/)
  const blocked = fakePost({controls, onClick: page => { page.signedOut = true }})
  await assert.rejects(blocked.get('--comments','--expand'), /verification required/)
})
