import {once} from 'node:events';
import {setTimeout as sleep} from 'node:timers/promises';

const chrome = 'http://127.0.0.1:9223';
const origins = new Set(['https://www.facebook.com', 'https://www.upwork.com']);

async function request(path, method = 'GET') {
  const response = await fetch(chrome + path, {method, signal: AbortSignal.timeout(5000)});
  if (!response.ok) throw new Error('Agent Chrome returned ' + response.status);
  return response;
}

function connection(socket) {
  const pending = new Map();
  let id = 0;
  socket.onmessage = ({data}) => {
    const reply = JSON.parse(data);
    const call = pending.get(reply.id);
    if (!call) return;
    if (reply.error) call.reject(new Error(reply.error.message));
    else call.resolve(reply.result);
  };
  socket.onclose = () => {
    for (const call of pending.values()) call.reject(new Error('Agent tab closed'));
  };
  return async (method, params) => {
    const key = ++id;
    let timer;
    try {
      return await new Promise((resolve, reject) => {
        pending.set(key, {resolve, reject});
        timer = setTimeout(() => reject(new Error(method + ' timed out')), 20000);
        socket.send(JSON.stringify({id: key, method, params}));
      });
    } finally {
      clearTimeout(timer);
      pending.delete(key);
    }
  };
}

// Own only the temporary tab. Never attach to an operator's open page.
export async function withPage(url, inspect) {
  const target = new URL(url);
  if (!origins.has(target.origin) || target.username || target.password)
    throw new Error('Expected a Facebook or Upwork HTTPS page');
  // The Press CLI opens the tab itself so it can close it after killing this process.
  const handed = process.env.READER_TAB_ID;
  if (handed && !/^[\w-]+$/.test(handed)) throw new Error('Invalid reader tab ID');
  const tab = handed ? {id: handed} : await (await request('/json/new?about:blank', 'PUT')).json();
  let socket;
  try {
    socket = new WebSocket(chrome.replace('http:', 'ws:') + '/devtools/page/' + tab.id);
    await once(socket, 'open', {signal: AbortSignal.timeout(5000)});
    const call = connection(socket);
    async function evaluate(expression) {
      const result = await call('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true});
      if (result.exceptionDetails)
        throw new Error(result.exceptionDetails.exception?.description || result.exceptionDetails.text);
      return result.result.value;
    }
    if (handed) {
      if (!await evaluate('location.href.startsWith("about:blank")')) throw new Error('Reader tab is already in use');
    }
    const navigation = await call('Page.navigate', {url: target.href});
    if (navigation.errorText) throw new Error(navigation.errorText);
    for (let attempt = 0; attempt < 80; attempt++) {
      if (await evaluate('!location.href.startsWith("about:blank") && document.readyState !== "loading"')) {
        return await inspect((fn, ...args) => evaluate(
          'location.origin === ' + JSON.stringify(target.origin) +
          ' ? (' + fn.toString() + ')(...' + JSON.stringify(args) +
          ') : (() => {throw Error("Unexpected redirect. Check agent sign-in.")})()'
        ));
      }
      await sleep(250);
    }
    throw new Error('Agent page did not load');
  } finally {
    socket?.close();
    if (!handed) await request('/json/close/' + tab.id);
  }
}
