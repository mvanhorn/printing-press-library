import {test} from 'node:test';
import assert from 'node:assert/strict';
import {runInNewContext} from 'node:vm';
import {withPage} from './market-browser.mjs';

test('rejects unrelated hosts before opening a tab', async () => {
  for (const url of ['https://www.facebook.com.example.org', 'http://www.upwork.com', 'https://user@www.upwork.com']) {
    await assert.rejects(withPage(url), /Expected/);
  }
});

test('only standalone tabs close in Node, and a tab in use is left alone', async t => {
  const paths = [];
  const origin = 'https://www.upwork.com';
  const location = {origin, href: origin + '/jobs/'};
  const target = location.href;
  const sent = [];
  class Socket extends EventTarget {
    constructor() {
      super();
      queueMicrotask(() => this.dispatchEvent(new Event('open')));
    }
    send(data) {
      const {id, method, params} = JSON.parse(data);
      const result = {};
      sent.push(method);
      if (method === 'Page.navigate') location.href = params.url;
      if (method === 'Runtime.evaluate') {
        try {
          result.result = {value: runInNewContext(params.expression, {location, document: {readyState:'complete'}})};
        } catch (error) {
          result.exceptionDetails = {text: error.message};
        }
      }
      this.onmessage({data: JSON.stringify({id, result})});
    }
    close() {}
  }
  const original = globalThis.WebSocket;
  t.after(() => {globalThis.WebSocket = original;});
  globalThis.WebSocket = Socket;
  t.mock.method(globalThis, 'fetch', async url => {
    paths.push(new URL(url).pathname);
    return Response.json({id: 'temporary'});
  });
  const arg = 'a "quoted" query with (parentheses)';
  assert.equal(await withPage(target, read => read(q => q, arg)), arg);
  await assert.rejects(withPage(target, read => read(() => {throw Error('missing field');})), /missing field/);
  location.origin = 'https://example.org';
  await assert.rejects(withPage(target, read => read(() => true)), /redirect/);
  assert.deepEqual(paths, Array(3).fill(['/json/new','/json/close/temporary']).flat());

  paths.length = 0;
  location.origin = origin;
  process.env.READER_TAB_ID = 'handed';
  t.after(() => {delete process.env.READER_TAB_ID;});
  location.href = 'about:blank#reader-x';
  assert.equal(await withPage(target, read => read(() => true)), true);
  assert.deepEqual(paths, []);

  // Someone else's page: no navigation and no close.
  location.href = origin + '/messages/';
  sent.length = paths.length = 0;
  await assert.rejects(withPage(target, read => read(() => true)), /already in use/);
  assert.deepEqual([paths, sent], [[], ['Runtime.evaluate']]);

  process.env.READER_TAB_ID = '../new';
  await assert.rejects(withPage(target, read => read(() => true)), /Invalid reader tab/);
  assert.deepEqual(paths, []);
});
